package jev

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

const DefaultURL = "https://api.typesafe.ai"

const CacheFor = 24 * time.Hour

type Client struct {
	URL      string
	Key      string
	Cache    string
	Attempts int
	HTTP     *http.Client
	Sleep    func(time.Duration)
	Now      func() time.Time
}

func CheckURL(raw string) error {
	u, err := url.Parse(raw)
	if err == nil && u.User == nil && u.RawQuery == "" && u.Fragment == "" {
		if u.Scheme == "https" && u.Host == "api.typesafe.ai" {
			return nil
		}
		host := u.Hostname()
		ip := net.ParseIP(host)
		if (u.Scheme == "http" || u.Scheme == "https") && (host == "localhost" || ip != nil && ip.IsLoopback()) {
			return nil
		}
	}
	return fmt.Errorf("refusing to send the key to %q: only %s or a loopback address is allowed", raw, DefaultURL)
}

func (c *Client) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

type Answer struct {
	ID            string          `json:"id"`
	Version       int             `json:"version"`
	Property      string          `json:"property"`
	Choice        string          `json:"choice"`
	Confidence    float64         `json:"confidence"`
	Probabilities json.RawMessage `json:"probabilities"`
	Model         string          `json:"model"`
	Blocking      bool            `json:"blocking,omitempty"`
	Runs          []string        `json:"runs,omitempty"`
}

type Result struct {
	Model       string   `json:"model"`
	Answers     []Answer `json:"answers"`
	InputTokens int      `json:"input_tokens"`
	AskedAt     string   `json:"asked_at"`
	Cached      bool     `json:"-"`
	Summarized  bool     `json:"-"`
	Overridden  bool     `json:"-"`
}

type apiResponse struct {
	Model   string `json:"model"`
	Answers map[string]struct {
		Type          string          `json:"type"`
		Choice        string          `json:"choice"`
		Confidence    float64         `json:"confidence"`
		Probabilities json.RawMessage `json:"probabilities"`
	} `json:"answers"`
	Usage struct {
		InputTokens int `json:"input_tokens"`
	} `json:"usage"`
}

func (c *Client) Ask(req *Request) (*Result, error) {
	if err := CheckURL(c.URL); err != nil {
		return nil, err
	}
	if err := Scan(evidence(req), c.Key); err != nil {
		return nil, err
	}
	known := c.knownModel()
	if res, ok := c.cached(req, known); ok {
		return res, nil
	}
	body, err := json.Marshal(req)
	if err != nil {
		return nil, err
	}
	raw, err := c.post(body)
	if err != nil {
		return nil, err
	}
	res, err := parse(raw, req)
	if err != nil {
		return nil, err
	}
	res.AskedAt = c.now().UTC().Format(time.RFC3339)
	if err := c.store(req, res); err != nil {
		return nil, fmt.Errorf("answers received but not cached: %w", err)
	}
	return res, nil
}

func evidence(req *Request) string {
	parts := []string{req.State.Instruction, req.State.Glossary, req.State.Diff}
	for _, q := range req.Questions {
		parts = append(parts, q.Instructions)
		for _, v := range q.Criteria {
			parts = append(parts, v)
		}
	}
	return strings.Join(parts, "\n")
}

func (c *Client) post(body []byte) ([]byte, error) {
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 60 * time.Second}
	}
	attempts := max(c.Attempts, 1)
	for attempt := 1; ; attempt++ {
		r, err := http.NewRequest(http.MethodPost, strings.TrimRight(c.URL, "/")+"/v1/systemone", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		r.Header.Set("Authorization", "Bearer "+c.Key)
		r.Header.Set("Content-Type", "application/json")
		resp, err := hc.Do(r)
		if err != nil {
			return nil, fmt.Errorf("JEV request failed and was not retried: %w", err)
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if err != nil {
			return nil, err
		}
		if resp.StatusCode == http.StatusOK {
			return raw, nil
		}
		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		if !retryable || attempt >= attempts {
			return nil, fmt.Errorf("JEV returned HTTP %d after %d attempt(s): %.200s", resp.StatusCode, attempt, raw)
		}
		c.sleep(backoff(attempt, resp.Header.Get("Retry-After")))
	}
}

func backoff(attempt int, retryAfter string) time.Duration {
	wait := time.Second << (attempt - 1)
	if s, err := strconv.Atoi(retryAfter); err == nil && time.Duration(s)*time.Second > wait {
		wait = time.Duration(s) * time.Second
	}
	return min(wait, 30*time.Second)
}

func (c *Client) sleep(d time.Duration) {
	if c.Sleep != nil {
		c.Sleep(d)
		return
	}
	time.Sleep(d)
}

func parse(raw []byte, req *Request) (*Result, error) {
	var r apiResponse
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("JEV response is not JSON: %w", err)
	}
	if r.Model == "" {
		return nil, errors.New("JEV response has no model")
	}
	res := &Result{Model: r.Model, InputTokens: r.Usage.InputTokens}
	for _, q := range req.Asked {
		var answer *Answer
		var runs []string
		counts := map[string]int{}
		for _, k := range q.Keys() {
			a, ok := r.Answers[k]
			if !ok || a.Type != "choice" || !slices.Contains(Choices, a.Choice) || math.IsNaN(a.Confidence) || a.Confidence < 0 || a.Confidence > 1 {
				return nil, fmt.Errorf("JEV answer for %s is missing or not one of %v", k, Choices)
			}
			counts[a.Choice]++
			if answer == nil || counts[a.Choice] > counts[answer.Choice] {
				answer = &Answer{ID: q.ID, Version: q.Version, Property: q.Property, Choice: a.Choice,
					Confidence: a.Confidence, Probabilities: a.Probabilities, Model: r.Model, Blocking: q.Blocking}
			}
			runs = append(runs, a.Choice)
		}
		if q.Blocking {
			answer.Runs = runs
		}
		res.Answers = append(res.Answers, *answer)
	}
	return res, nil
}

func cacheKey(req *Request, model string) string {
	versions := map[string]int{}
	for _, q := range req.Asked {
		versions[q.ID] = q.Version
	}
	b, _ := json.Marshal(struct {
		Model     string                 `json:"model"`
		State     State                  `json:"state"`
		Questions map[string]APIQuestion `json:"questions"`
		Versions  map[string]int         `json:"versions"`
	}{model, req.State, req.Questions, versions})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func (c *Client) knownModel() string {
	if c.Cache == "" {
		return Model
	}
	b, err := os.ReadFile(filepath.Join(c.Cache, "model"))
	if m := strings.TrimSpace(string(b)); err == nil && m != "" {
		return m
	}
	return Model
}

func (c *Client) cached(req *Request, model string) (*Result, bool) {
	if c.Cache == "" {
		return nil, false
	}
	b, err := os.ReadFile(filepath.Join(c.Cache, cacheKey(req, model)+".json"))
	if err != nil {
		return nil, false
	}
	var res Result
	if json.Unmarshal(b, &res) != nil || res.Model != model || len(res.Answers) != len(req.Asked) {
		return nil, false
	}
	asked, err := time.Parse(time.RFC3339, res.AskedAt)
	if err != nil || c.now().Sub(asked) >= CacheFor {
		return nil, false
	}
	res.Cached = true
	return &res, true
}

func (c *Client) store(req *Request, res *Result) error {
	if c.Cache == "" {
		return nil
	}
	if err := os.MkdirAll(c.Cache, 0o755); err != nil {
		return err
	}
	b, err := json.MarshalIndent(res, "", "  ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(c.Cache, cacheKey(req, res.Model)+".json"), append(b, '\n'), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(c.Cache, "model"), []byte(res.Model+"\n"), 0o644)
}

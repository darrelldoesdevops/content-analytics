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

// ErrUnavailable marks a missing key or a JEV API failure. Those never fail
// the pull request check; every other error does.
var ErrUnavailable = errors.New("JEV unavailable")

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
	NoConfidence  bool            `json:"no_confidence,omitempty"`
	Model         string          `json:"model"`
	Blocking      bool            `json:"blocking,omitempty"`
	Runs          []Run           `json:"runs,omitempty"`
}

// Run is one of the separate requests that ask a blocking question.
type Run struct {
	Choice       string  `json:"choice"`
	Confidence   float64 `json:"confidence"`
	NoConfidence bool    `json:"no_confidence,omitempty"`
	Model        string  `json:"model"`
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

// AskAll asks the advisory questions in one cached request, and each
// blocking question in Runs separate requests that skip the cache.
func (c *Client) AskAll(req *Request) (*Result, error) {
	res := &Result{}
	var advisory []Question
	for _, q := range req.Asked {
		if !q.Blocking {
			advisory = append(advisory, q)
		}
	}
	if len(advisory) > 0 {
		r, err := c.Ask(req.only(advisory...))
		if err != nil {
			return nil, err
		}
		res = r
	}
	fresh := *c
	fresh.Cache = ""
	for _, q := range req.Asked {
		if !q.Blocking {
			continue
		}
		var runs []Run
		for range Runs {
			r, err := fresh.Ask(req.only(q))
			if err != nil {
				return nil, err
			}
			a := r.Answers[0]
			runs = append(runs, Run{Choice: a.Choice, Confidence: a.Confidence, NoConfidence: a.NoConfidence, Model: a.Model})
		}
		res.Answers = append(res.Answers, blockingAnswer(q, runs))
		if res.Model == "" {
			res.Model = runs[0].Model
		}
	}
	slices.SortFunc(res.Answers, func(a, b Answer) int { return strings.Compare(a.ID, b.ID) })
	return res, nil
}

func (req *Request) only(qs ...Question) *Request {
	one := &Request{Model: req.Model, State: req.State, Questions: map[string]APIQuestion{}, Asked: qs, Summarized: req.Summarized}
	for _, q := range qs {
		one.Questions[q.ID] = req.Questions[q.ID]
	}
	return one
}

func blockingAnswer(q Question, runs []Run) Answer {
	counts := map[string]int{}
	best := runs[0]
	for _, r := range runs {
		counts[r.Choice]++
		if counts[r.Choice] > counts[best.Choice] {
			best = r
		}
	}
	return Answer{ID: q.ID, Version: q.Version, Property: q.Property, Choice: best.Choice, Confidence: best.Confidence,
		NoConfidence: best.NoConfidence, Model: best.Model, Blocking: true, Runs: runs}
}

type apiResponse struct {
	Model   string `json:"model"`
	Answers map[string]struct {
		Type          string          `json:"type"`
		Choice        string          `json:"choice"`
		Confidence    *float64        `json:"confidence"`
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
	if err := ScanRequest(req, c.Key); err != nil {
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
			return nil, fmt.Errorf("%w: JEV request failed and was not retried: %w", ErrUnavailable, err)
		}
		raw, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		_ = resp.Body.Close()
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
		}
		if resp.StatusCode == http.StatusOK {
			return raw, nil
		}
		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		if !retryable || attempt >= attempts {
			return nil, fmt.Errorf("%w: JEV returned HTTP %d after %d attempt(s): %.200s", ErrUnavailable, resp.StatusCode, attempt, raw)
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
		return nil, fmt.Errorf("%w: JEV response is not JSON: %w", ErrUnavailable, err)
	}
	if r.Model == "" {
		return nil, fmt.Errorf("%w: JEV response has no model", ErrUnavailable)
	}
	res := &Result{Model: r.Model, InputTokens: r.Usage.InputTokens}
	for _, q := range req.Asked {
		a, ok := r.Answers[q.ID]
		if !ok || a.Type != "choice" || !slices.Contains(Choices, a.Choice) {
			return nil, fmt.Errorf("%w: JEV answer for %s is missing or not one of %v", ErrUnavailable, q.ID, Choices)
		}
		answer := Answer{ID: q.ID, Version: q.Version, Property: q.Property, Choice: a.Choice,
			NoConfidence: a.Confidence == nil, Probabilities: a.Probabilities, Model: r.Model}
		if a.Confidence != nil {
			if c := *a.Confidence; math.IsNaN(c) || c < 0 || c > 1 {
				return nil, fmt.Errorf("%w: JEV answer for %s has confidence %v, not 0 to 1", ErrUnavailable, q.ID, c)
			}
			answer.Confidence = *a.Confidence
		}
		res.Answers = append(res.Answers, answer)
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

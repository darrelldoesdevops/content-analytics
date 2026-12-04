package jev_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/jev"
)

const fakeKey = "fake-key-for-tests"

type fakeJEV struct {
	hits     atomic.Int32
	statuses []int
	model    string
	srv      *httptest.Server
}

func newFake(t *testing.T, model string, statuses ...int) *fakeJEV {
	t.Helper()
	f := &fakeJEV{statuses: statuses, model: model}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(f.hits.Add(1))
		if r.Method != http.MethodPost || r.URL.Path != "/v1/systemone" {
			t.Errorf("%s %s, want POST /v1/systemone", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer "+fakeKey {
			t.Error("request did not carry the fake key as a bearer token")
		}
		if n <= len(f.statuses) && f.statuses[n-1] != http.StatusOK {
			w.WriteHeader(f.statuses[n-1])
			return
		}
		var req jev.Request
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
		}
		answers := map[string]any{}
		for id := range req.Questions {
			answers[id] = map[string]any{"type": "choice", "choice": "violation", "confidence": 0.8,
				"probabilities": map[string]any{"conforms": 0.1, "violation": 0.85, "not_applicable": 0.03, "insufficient_context": 0.02}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": f.model, "answers": answers,
			"usage": map[string]int{"input_tokens": 900, "output_tokens": 4}})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func pageRequest(t *testing.T) *jev.Request {
	t.Helper()
	req, err := jev.Build(bank(t), readFile(t, filepath.Join("..", "..", "testdata", "jev", "page-text.diff")), "glossary")
	if err != nil || req == nil {
		t.Fatalf("Build: %v, %v", req, err)
	}
	return req
}

func client(f *fakeJEV, cache string, slept *[]time.Duration) *jev.Client {
	return &jev.Client{URL: f.srv.URL, Key: fakeKey, Cache: cache, Attempts: 4,
		Sleep: func(d time.Duration) { *slept = append(*slept, d) }}
}

func TestAsk(t *testing.T) {
	t.Run("stores the versioned model beside each answer", func(t *testing.T) {
		f := newFake(t, "jev-1.14.0")
		var slept []time.Duration
		res, err := client(f, t.TempDir(), &slept).Ask(pageRequest(t))
		if err != nil {
			t.Fatal(err)
		}
		if res.Model != "jev-1.14.0" || res.Cached {
			t.Errorf("model %q cached %v", res.Model, res.Cached)
		}
		if len(res.Answers) != len(bank(t)) {
			t.Fatalf("%d answers", len(res.Answers))
		}
		versions := map[string]int{}
		for _, q := range bank(t) {
			versions[q.ID] = q.Version
		}
		for _, a := range res.Answers {
			if a.Model != "jev-1.14.0" || a.Choice != "violation" || a.Version != versions[a.ID] {
				t.Errorf("answer %+v", a)
			}
		}
	})

	t.Run("caches by evidence, question version and model version", func(t *testing.T) {
		f := newFake(t, "jev-1.14.0")
		cache := t.TempDir()
		var slept []time.Duration
		c := client(f, cache, &slept)
		if _, err := c.Ask(pageRequest(t)); err != nil {
			t.Fatal(err)
		}
		res, err := c.Ask(pageRequest(t))
		if err != nil {
			t.Fatal(err)
		}
		if !res.Cached || f.hits.Load() != 1 || res.Model != "jev-1.14.0" {
			t.Fatalf("repeat: cached %v, %d calls, model %q", res.Cached, f.hits.Load(), res.Model)
		}

		changed := pageRequest(t)
		changed.State.Diff += "+<p>one more line</p>\n"
		if res, _ := c.Ask(changed); res.Cached {
			t.Error("new evidence was served from the cache")
		}

		bumped := pageRequest(t)
		bumped.Asked[0].Version++
		if res, _ := c.Ask(bumped); res.Cached {
			t.Error("a new question version was served from the cache")
		}

		if err := os.WriteFile(filepath.Join(cache, "model"), []byte("jev-1.15.0\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if res, _ := c.Ask(pageRequest(t)); res.Cached {
			t.Error("a new model version was served from the cache")
		}
		if f.hits.Load() != 4 {
			t.Errorf("%d calls, want 4", f.hits.Load())
		}
	})

	t.Run("a cached answer expires after 24 hours", func(t *testing.T) {
		f := newFake(t, "jev-1.14.0")
		var slept []time.Duration
		c := client(f, t.TempDir(), &slept)
		start := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
		c.Now = func() time.Time { return start }
		if _, err := c.Ask(pageRequest(t)); err != nil {
			t.Fatal(err)
		}
		c.Now = func() time.Time { return start.Add(23 * time.Hour) }
		if res, err := c.Ask(pageRequest(t)); err != nil || !res.Cached {
			t.Fatalf("23 hours later: cached %v, err %v", res != nil && res.Cached, err)
		}
		c.Now = func() time.Time { return start.Add(25 * time.Hour) }
		if res, err := c.Ask(pageRequest(t)); err != nil || res.Cached {
			t.Fatalf("25 hours later: cached %v, err %v", res != nil && res.Cached, err)
		}
		if f.hits.Load() != 2 {
			t.Errorf("%d calls, want 2", f.hits.Load())
		}
	})

	t.Run("refuses a URL that is not the JEV API or loopback", func(t *testing.T) {
		c := &jev.Client{URL: "https://example.com", Key: fakeKey}
		if _, err := c.Ask(pageRequest(t)); err == nil {
			t.Fatal("sent the key to another host")
		}
	})

	t.Run("backs off on 429 and 5xx, then succeeds", func(t *testing.T) {
		f := newFake(t, "jev-1.14.0", http.StatusTooManyRequests, http.StatusServiceUnavailable)
		var slept []time.Duration
		if _, err := client(f, t.TempDir(), &slept).Ask(pageRequest(t)); err != nil {
			t.Fatal(err)
		}
		if f.hits.Load() != 3 || len(slept) != 2 || slept[1] <= slept[0] {
			t.Errorf("%d calls, slept %v; want 3 calls and a growing wait", f.hits.Load(), slept)
		}
	})

	t.Run("stops after the attempt limit instead of retrying forever", func(t *testing.T) {
		f := newFake(t, "jev-1.14.0", 500, 502, 529, 500, 500, 500)
		var slept []time.Duration
		_, err := client(f, t.TempDir(), &slept).Ask(pageRequest(t))
		if err == nil || !strings.Contains(err.Error(), "529") && !strings.Contains(err.Error(), "500") {
			t.Fatalf("err = %v", err)
		}
		if f.hits.Load() != 4 || len(slept) != 3 {
			t.Errorf("%d calls, %d waits; want 4 and 3", f.hits.Load(), len(slept))
		}
	})

	t.Run("does not retry other errors", func(t *testing.T) {
		f := newFake(t, "jev-1.14.0", http.StatusBadRequest)
		var slept []time.Duration
		if _, err := client(f, t.TempDir(), &slept).Ask(pageRequest(t)); err == nil {
			t.Fatal("a 400 succeeded")
		}
		if f.hits.Load() != 1 || len(slept) != 0 {
			t.Errorf("%d calls, %d waits; want 1 and 0", f.hits.Load(), len(slept))
		}
	})

	t.Run("the secret scan refuses to send", func(t *testing.T) {
		f := newFake(t, "jev-1.14.0")
		req := pageRequest(t)
		fakeAWS := "AKIA" + strings.Repeat("Q", 16)
		req.State.Diff += "+<p>" + fakeAWS + "</p>\n"
		var slept []time.Duration
		_, err := client(f, t.TempDir(), &slept).Ask(req)
		if err == nil {
			t.Fatal("sent a request holding a secret pattern")
		}
		if strings.Contains(err.Error(), fakeAWS) {
			t.Error("the refusal printed the matched value")
		}
		if f.hits.Load() != 0 {
			t.Errorf("%d calls reached the server", f.hits.Load())
		}
	})

	t.Run("the secret scan refuses evidence holding the key itself", func(t *testing.T) {
		f := newFake(t, "jev-1.14.0")
		req := pageRequest(t)
		req.State.Diff += "+<p>" + fakeKey + "</p>\n"
		var slept []time.Duration
		if _, err := client(f, t.TempDir(), &slept).Ask(req); err == nil || f.hits.Load() != 0 {
			t.Fatalf("err %v, %d calls", err, f.hits.Load())
		}
	})
}

func TestScan(t *testing.T) {
	for name, text := range map[string]string{
		"private key":   "-----BEGIN RSA " + "PRIVATE KEY-----",
		"GitHub token":  "gh" + "p_" + strings.Repeat("a", 36),
		"Google key":    "AI" + "za" + strings.Repeat("b", 35),
		"bearer token":  "Authorization: Bearer " + strings.Repeat("c", 24),
		"assigned key":  "api_key = \"" + strings.Repeat("d", 20) + "\"",
		"Slack token":   "xo" + "xb-" + strings.Repeat("1", 12),
		"Google OAuth":  "ya" + "29." + strings.Repeat("e", 24),
		"OAuth secret":  "GOC" + "SPX-" + strings.Repeat("f", 24),
		"AWS access ID": "AS" + "IA" + strings.Repeat("Z", 16),
	} {
		if err := jev.Scan(text, ""); err == nil {
			t.Errorf("%s passed the scan", name)
		}
	}
	if err := jev.Scan(readFile(t, filepath.Join("..", "..", "testdata", "jev", "page-text.diff")), fakeKey); err != nil {
		t.Errorf("the made-up page diff failed the scan: %v", err)
	}
}

func TestCheckURL(t *testing.T) {
	for u, ok := range map[string]bool{
		"https://api.typesafe.ai":       true,
		"https://api.typesafe.ai/":      true,
		"http://127.0.0.1:4100":         true,
		"http://localhost:4100":         true,
		"http://[::1]:4100":             true,
		"http://api.typesafe.ai":        false,
		"https://api.typesafe.ai.evil":  false,
		"https://evil.example.com":      false,
		"https://user@api.typesafe.ai":  false,
		"ftp://127.0.0.1":               false,
		"https://api.typesafe.ai:8443/": false,
		"not a url":                     false,
	} {
		if err := jev.CheckURL(u); (err == nil) != ok {
			t.Errorf("CheckURL(%q) = %v, want allowed %v", u, err, ok)
		}
	}
}

func TestComment(t *testing.T) {
	res := jev.Result{Model: "jev-1.14.0", Answers: []jev.Answer{{ID: "PAGE-001", Version: 1, Property: "p", Choice: "violation", Confidence: 0.8, Model: "jev-1.14.0"}}}
	got := jev.Comment(&res, nil)
	for _, want := range []string{jev.Marker, "<details>", "</details>", "PAGE-001", "violation", "jev-1.14.0"} {
		if !strings.Contains(got, want) {
			t.Errorf("comment is missing %q:\n%s", want, got)
		}
	}
	failed := jev.Comment(nil, os.ErrNotExist)
	if !strings.Contains(failed, "<details>") || !strings.Contains(failed, os.ErrNotExist.Error()) {
		t.Errorf("failure comment:\n%s", failed)
	}
}

func TestStoredResultKeepsTheVerdict(t *testing.T) {
	none := jev.Run{Choice: "violation", NoConfidence: true, Model: "jev-1.14.0"}
	res := jev.Result{Model: "jev-1.14.0", Answers: []jev.Answer{
		{ID: "PAGE-001", Choice: "violation", NoConfidence: true, Model: "jev-1.14.0"},
		{ID: "PR-001", Choice: "violation", NoConfidence: true, Model: "jev-1.14.0", Blocking: true, Runs: []jev.Run{none, none, none}}}}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var stored jev.Result
	if err := json.Unmarshal(b, &stored); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(jev.Blocked(&stored), []string{"PR-001"}) || stored.Answers[0].Shown() != "no confidence" ||
		stored.Answers[1].Shown() != "no confidence, no confidence, no confidence" {
		t.Errorf("stored as %s; read back blocked %v, shown %q and %q", b, jev.Blocked(&stored), stored.Answers[0].Shown(), stored.Answers[1].Shown())
	}
}

func TestMissingConfidence(t *testing.T) {
	for _, c := range []struct {
		name, answer     string
		missing, blocked bool
		confidence       float64
	}{
		{"null", `{"type": "choice", "choice": "violation", "confidence": null}`, true, true, 0},
		{"omitted", `{"type": "choice", "choice": "violation"}`, true, true, 0},
		{"zero", `{"type": "choice", "choice": "violation", "confidence": 0}`, false, false, 0},
		{"one", `{"type": "choice", "choice": "violation", "confidence": 1}`, false, true, 1},
		{"0.59", `{"type": "choice", "choice": "violation", "confidence": 0.59}`, false, false, 0.59},
	} {
		t.Run("a confidence that is "+c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"model": "jev-1.14.0", "answers": {"PR-001": ` + c.answer + `}}`))
			}))
			t.Cleanup(srv.Close)
			req, err := jev.Build(bank(t), readFile(t, filepath.Join("..", "..", "testdata", "jev", "two-features.diff")), "glossary")
			if err != nil || req == nil || len(req.Asked) != 1 {
				t.Fatalf("Build: %v, %v", req, err)
			}
			res, err := (&jev.Client{URL: srv.URL, Key: fakeKey}).AskAll(req)
			if err != nil {
				t.Fatal(err)
			}
			a := res.Answers[0]
			if a.NoConfidence != c.missing || a.Runs[0].NoConfidence != c.missing || a.Runs[2].NoConfidence != c.missing {
				t.Errorf("answer %+v; want no confidence %v on the answer and each run", a, c.missing)
			}
			if a.Confidence != c.confidence || a.Runs[1].Confidence != c.confidence {
				t.Errorf("answer %+v; want confidence %v", a, c.confidence)
			}
			if blocked := len(jev.Blocked(res)) > 0; blocked != c.blocked {
				t.Errorf("blocked %v, want %v", blocked, c.blocked)
			}
		})
	}

	for _, confidence := range []string{"1.5", "-0.1"} {
		t.Run("a confidence of "+confidence+" is refused", func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(`{"model": "jev-1.14.0", "answers": {"PR-001": {"type": "choice", "choice": "violation", "confidence": ` + confidence + `}}}`))
			}))
			t.Cleanup(srv.Close)
			req, err := jev.Build(bank(t), readFile(t, filepath.Join("..", "..", "testdata", "jev", "two-features.diff")), "glossary")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := (&jev.Client{URL: srv.URL, Key: fakeKey}).AskAll(req); err == nil {
				t.Errorf("accepted a confidence of %s", confidence)
			}
		})
	}
}

func TestUnknownChoiceRefused(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"model": "jev-1.14.0", "answers": {"PR-001": {"type": "choice", "choice": "maybe", "confidence": 0.9}}}`))
	}))
	t.Cleanup(srv.Close)
	req, err := jev.Build(bank(t), readFile(t, filepath.Join("..", "..", "testdata", "jev", "two-features.diff")), "glossary")
	if err != nil {
		t.Fatal(err)
	}
	if res, err := (&jev.Client{URL: srv.URL, Key: fakeKey}).AskAll(req); err == nil || !strings.Contains(err.Error(), "not one of") {
		t.Errorf("AskAll = %+v, %v; want an answer that is not one of the choices refused", res, err)
	}
}

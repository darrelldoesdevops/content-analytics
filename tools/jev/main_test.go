package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/jev"
)

func fakeJEV(t *testing.T, status int) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		var req struct {
			Questions map[string]any `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		answers := map[string]any{}
		for id := range req.Questions {
			answers[id] = map[string]any{"type": "choice", "choice": "violation", "confidence": 0.9,
				"probabilities": map[string]any{"conforms": 0.05, "violation": 0.9, "not_applicable": 0.03, "insufficient_context": 0.02}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "jev-1.14.0", "answers": answers, "usage": map[string]int{"input_tokens": 1}})
	}))
	t.Cleanup(srv.Close)
	return srv, &hits
}

func jevArgs(t *testing.T, srv *httptest.Server, diff string, extra ...string) []string {
	t.Helper()
	t.Setenv("TYPESAFE_API_KEY", "fake-key-for-tests")
	root := filepath.Join("..", "..")
	return append([]string{
		"--diff", filepath.Join(root, "testdata", "jev", diff),
		"--bank", filepath.Join(root, "docs", "jev", "questions.json"),
		"--glossary", filepath.Join(root, "GLOSSARY.md"),
		"--cache", t.TempDir(),
		"--api", srv.URL}, extra...)
}

func pageBankFile(t *testing.T) string {
	t.Helper()
	bank, err := jev.LoadBank(filepath.Join("..", "..", "docs", "jev", "questions.json"))
	if err != nil {
		t.Fatal(err)
	}
	bank = slices.DeleteFunc(bank, func(q jev.Question) bool { return !strings.HasPrefix(q.ID, "PAGE-") })
	b, err := json.Marshal(bank)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "questions.json")
	if err := os.WriteFile(file, b, 0o644); err != nil {
		t.Fatal(err)
	}
	return file
}

func runJEV(t *testing.T, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(args, &out)
	return out.String(), err
}

func mustJEV(t *testing.T, args ...string) string {
	t.Helper()
	out, err := runJEV(t, args...)
	if err != nil {
		t.Fatalf("jev %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func TestJEV(t *testing.T) {
	t.Run("a diff matching no question sends nothing and writes no comment", func(t *testing.T) {
		srv, hits := fakeJEV(t, http.StatusOK)
		comment := filepath.Join(t.TempDir(), "comment.md")
		out := mustJEV(t, jevArgs(t, srv, "no-page.diff", "--comment", comment, "--bank", pageBankFile(t))...)
		if hits.Load() != 0 || !strings.Contains(out, "nothing sent") {
			t.Errorf("%d calls, output:\n%s", hits.Load(), out)
		}
		if _, err := os.Stat(comment); !os.IsNotExist(err) {
			t.Error("wrote a comment for a diff matching no question")
		}
	})

	t.Run("writes one collapsed comment and succeeds whatever the answers", func(t *testing.T) {
		srv, hits := fakeJEV(t, http.StatusOK)
		comment := filepath.Join(t.TempDir(), "comment.md")
		mustJEV(t, jevArgs(t, srv, "page-text.diff", "--comment", comment)...)
		body, err := os.ReadFile(comment)
		if err != nil {
			t.Fatal(err)
		}
		if hits.Load() != 1 || !strings.Contains(string(body), "<details>") || !strings.Contains(string(body), "violation") {
			t.Errorf("%d calls, comment:\n%s", hits.Load(), body)
		}
	})

	t.Run("succeeds with a comment when JEV refuses the request", func(t *testing.T) {
		srv, _ := fakeJEV(t, http.StatusBadRequest)
		comment := filepath.Join(t.TempDir(), "comment.md")
		mustJEV(t, jevArgs(t, srv, "page-text.diff", "--comment", comment)...)
		body, err := os.ReadFile(comment)
		if err != nil || !strings.Contains(string(body), "HTTP 400") {
			t.Errorf("comment %q, %v", body, err)
		}
	})

	t.Run("refuses a non-JEV host before the key is read", func(t *testing.T) {
		srv, hits := fakeJEV(t, http.StatusOK)
		args := jevArgs(t, srv, "page-text.diff", "--api", "https://example.com", "--env", filepath.Join(t.TempDir(), ".env"))
		t.Setenv("TYPESAFE_API_KEY", "")
		_, err := runJEV(t, args...)
		if err == nil || !strings.Contains(err.Error(), "example.com") || strings.Contains(err.Error(), "TYPESAFE_API_KEY") || strings.Contains(err.Error(), ".env") {
			t.Fatalf("err = %v; want a refusal of the host before any key lookup", err)
		}
		if hits.Load() != 0 {
			t.Errorf("%d calls", hits.Load())
		}
	})

	t.Run("fails locally without --comment so the writing agent sees it", func(t *testing.T) {
		srv, _ := fakeJEV(t, http.StatusBadRequest)
		if _, err := runJEV(t, jevArgs(t, srv, "page-text.diff")...); err == nil {
			t.Error("a refused request succeeded without --comment")
		}
	})
}

func TestOneThing(t *testing.T) {
	for _, fixture := range []string{"two-features.diff", "rename.diff"} {
		t.Run(fixture+" asks PR-001 alone and comments its answer", func(t *testing.T) {
			srv, hits := fakeJEV(t, http.StatusOK)
			comment := filepath.Join(t.TempDir(), "comment.md")
			out := mustJEV(t, jevArgs(t, srv, fixture, "--comment", comment)...)
			body, err := os.ReadFile(comment)
			if err != nil {
				t.Fatal(err)
			}
			if hits.Load() != 1 || !strings.Contains(out, "asking jev-latest: PR-001\n") || !strings.Contains(string(body), "| PR-001 v1 |") {
				t.Errorf("%d calls, output:\n%s\ncomment:\n%s", hits.Load(), out, body)
			}
		})
	}
}

func fakeRuns(t *testing.T, status int, runs ...string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		var req struct {
			Questions map[string]any `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		answers := map[string]any{}
		for key := range req.Questions {
			choice := "conforms"
			if _, run, ok := strings.Cut(key, "#"); ok {
				n, _ := strconv.Atoi(run)
				choice = runs[n-1]
			}
			answers[key] = map[string]any{"type": "choice", "choice": choice, "confidence": 0.9}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "jev-1.14.0", "answers": answers})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestBlocking(t *testing.T) {
	for _, c := range []struct {
		name     string
		status   int
		runs     []string
		override bool
		blocks   bool
		comment  string
	}{
		{"3 of 3 violations block", http.StatusOK, []string{"violation", "violation", "violation"}, false, true, "**PR-001 blocks**"},
		{"2 of 3 violations block", http.StatusOK, []string{"violation", "conforms", "violation"}, false, true, "`violation`, `conforms`, `violation`"},
		{"1 of 3 violations does not block", http.StatusOK, []string{"violation", "not_applicable", "insufficient_context"}, false, false, "JEV answers, advisory"},
		{"insufficient context never blocks", http.StatusOK, []string{"insufficient_context", "insufficient_context", "violation"}, false, false, "JEV answers, advisory"},
		{"jev-override passes a block and says so", http.StatusOK, []string{"violation", "violation", "violation"}, true, false, "**PR-001 overridden**"},
		{"an API error reports and does not block", http.StatusUnauthorized, nil, false, false, "HTTP 401"},
	} {
		t.Run(c.name, func(t *testing.T) {
			srv := fakeRuns(t, c.status, c.runs...)
			dir := t.TempDir()
			comment, blocked := filepath.Join(dir, "comment.md"), filepath.Join(dir, "blocked")
			args := jevArgs(t, srv, "two-features.diff", "--comment", comment, "--blocked", blocked)
			if c.override {
				args = append(args, "--override")
			}
			out := mustJEV(t, args...)
			body, err := os.ReadFile(comment)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(body), c.comment) {
				t.Errorf("comment is missing %q:\n%s", c.comment, body)
			}
			ids, err := os.ReadFile(blocked)
			if c.blocks && string(ids) != "PR-001\n" {
				t.Errorf("blocked file %q, %v; want PR-001\noutput:\n%s", ids, err, out)
			}
			if !c.blocks && !os.IsNotExist(err) {
				t.Errorf("wrote a blocked file %q for a pull request that does not block", ids)
			}
		})
	}

	t.Run("a missing key reports and does not block", func(t *testing.T) {
		srv := fakeRuns(t, http.StatusOK, "violation", "violation", "violation")
		dir := t.TempDir()
		comment, blocked := filepath.Join(dir, "comment.md"), filepath.Join(dir, "blocked")
		args := jevArgs(t, srv, "two-features.diff", "--comment", comment, "--blocked", blocked, "--env", filepath.Join(dir, ".env"))
		t.Setenv("TYPESAFE_API_KEY", "")
		mustJEV(t, args...)
		body, _ := os.ReadFile(comment)
		if !strings.Contains(string(body), "no answers") {
			t.Errorf("comment:\n%s", body)
		}
		if _, err := os.Stat(blocked); !os.IsNotExist(err) {
			t.Error("wrote a blocked file without answers")
		}
	})

	t.Run("without --comment a block fails the command for the writing agent", func(t *testing.T) {
		srv := fakeRuns(t, http.StatusOK, "violation", "violation", "conforms")
		if _, err := runJEV(t, jevArgs(t, srv, "two-features.diff")...); err == nil || !strings.Contains(err.Error(), "PR-001 blocks") {
			t.Errorf("err = %v, want PR-001 blocks", err)
		}
	})
}

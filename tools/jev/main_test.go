package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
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

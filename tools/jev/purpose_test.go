package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

type fakePurpose struct {
	srv *httptest.Server
	mu  sync.Mutex
	got map[string][]string
}

func purposeFake(t *testing.T) *fakePurpose {
	t.Helper()
	f := &fakePurpose{got: map[string][]string{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			State     map[string]string `json:"state"`
			Questions map[string]any    `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		answers := map[string]any{}
		f.mu.Lock()
		for id := range req.Questions {
			f.got[id] = append(f.got[id], req.State["purpose"])
			answers[id] = map[string]any{"type": "choice", "choice": "violation", "confidence": 0.9}
		}
		f.mu.Unlock()
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "jev-1.14.0", "answers": answers})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func TestStatedPurpose(t *testing.T) {
	t.Run("the title and the Why section go to JEV as state.purpose", func(t *testing.T) {
		f := purposeFake(t)
		comment, _ := commentFiles(t)
		mustJEV(t, jevArgs(t, f.srv, "two-features.diff", "--comment", comment)...)
		want := "Shorts reads\n\nDarrell sees each Short's reads beside the long-form ones. Closes #900."
		if got := f.got["PR-001"]; len(got) != 3 || got[0] != want || got[1] != want || got[2] != want {
			t.Errorf("PR-001 purposes sent = %q, want 3 of %q", got, want)
		}
	})

	for _, c := range []struct {
		name string
		args []string
	}{
		{"a body with no Why section", []string{"--body", filepath.Join("..", "..", "testdata", "jev", "no-page.diff")}},
		{"no --body, as in a local run", []string{"--body", "", "--title", ""}},
	} {
		t.Run(c.name+" asks nothing, says so and does not block", func(t *testing.T) {
			f := purposeFake(t)
			comment, blocked := commentFiles(t)
			args := append(jevArgs(t, f.srv, "two-features.diff", "--comment", comment, "--blocked", blocked), c.args...)
			out := mustJEV(t, args...)
			if len(f.got) != 0 {
				t.Errorf("asked %v", f.got)
			}
			if !strings.Contains(out, "PR-001 not asked: the pull request states no purpose") || strings.Contains(out, "asking") {
				t.Errorf("output:\n%s", out)
			}
			if body := readComment(t, comment); !strings.Contains(body, "**PR-001 not asked**") || !strings.Contains(body, "does not block") {
				t.Errorf("comment:\n%s", body)
			}
			if _, err := os.Stat(blocked); !os.IsNotExist(err) {
				t.Error("wrote a blocked file with no purpose")
			}
			if _, err := runJEV(t, append(jevArgs(t, f.srv, "two-features.diff"), c.args...)...); err != nil {
				t.Errorf("a local run with no purpose failed: %v", err)
			}
		})
	}

	t.Run("with no purpose the page questions are still asked", func(t *testing.T) {
		f := purposeFake(t)
		comment, _ := commentFiles(t)
		mustJEV(t, jevArgs(t, f.srv, "page-text.diff", "--comment", comment, "--body", "")...)
		if _, ok := f.got["PR-001"]; ok || len(f.got["PAGE-001"]) != 1 {
			t.Errorf("asked %v, want the page questions once and no PR-001", f.got)
		}
		if body := readComment(t, comment); !strings.Contains(body, "| PAGE-001 v1 |") || !strings.Contains(body, "**PR-001 not asked**") {
			t.Errorf("comment:\n%s", body)
		}
	})

	t.Run("when JEV fails, the comment still says PR-001 was not asked", func(t *testing.T) {
		srv, _ := fakeJEV(t, http.StatusBadRequest)
		comment, _ := commentFiles(t)
		mustJEV(t, jevArgs(t, srv, "page-text.diff", "--comment", comment, "--body", "")...)
		if body := readComment(t, comment); !strings.Contains(body, "no answers this run") || !strings.Contains(body, "**PR-001 not asked**") {
			t.Errorf("comment:\n%s", body)
		}
	})

	t.Run("a missing body file fails", func(t *testing.T) {
		f := purposeFake(t)
		comment, _ := commentFiles(t)
		args := jevArgs(t, f.srv, "two-features.diff", "--comment", comment, "--body", filepath.Join(t.TempDir(), "missing.md"))
		if _, err := runJEV(t, args...); err == nil || !strings.Contains(err.Error(), "missing.md") {
			t.Errorf("err = %v, want the missing body named", err)
		}
	})
}

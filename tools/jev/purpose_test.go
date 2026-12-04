package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/jev"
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

	for _, c := range []struct{ name, body string }{
		{"no --body, as in a bare local run", ""},
		{"a body with no Why section", "## What changed\n- `ca show` prints the Labels.\n"},
		{"a Why line that Go reads as a link reference, after a no-break space", "## Why\n[a]:\u00a0labels need a show command so Darrell sees them.\n"},
		{"a details line with a dotted capital I before Why", "<DETA\u0130LS>\n\n## Why\nLabels need a show command so Darrell sees them.\n"},
		{"a Why heading that ends in a control character", "## Why\x1c\nLabels need a show command so Darrell sees them.\n"},
	} {
		t.Run(c.name+" fails the check and asks nothing", func(t *testing.T) {
			f := purposeFake(t)
			comment, blocked := commentFiles(t)
			body := ""
			if c.body != "" {
				body = filepath.Join(t.TempDir(), "body.md")
				if err := os.WriteFile(body, []byte(c.body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			for _, args := range [][]string{
				jevArgs(t, f.srv, "two-features.diff", "--comment", comment, "--blocked", blocked, "--body", body),
				jevArgs(t, f.srv, "two-features.diff", "--body", body),
			} {
				out, err := runJEV(t, args...)
				if !errors.Is(err, jev.ErrNoPurpose) || !strings.Contains(err.Error(), "PR-001") || !strings.Contains(err.Error(), "## Why") {
					t.Errorf("err = %v, want PR-001 to fail with no stated purpose", err)
				}
				if strings.Contains(out, "not asked") || strings.Contains(out, "asking") {
					t.Errorf("output:\n%s", out)
				}
			}
			if len(f.got) != 0 {
				t.Errorf("asked %v", f.got)
			}
			if got := readComment(t, comment); !strings.Contains(got, "no answers this run") || !strings.Contains(got, "This fails the check.") ||
				!strings.Contains(got, "## Why") || strings.Contains(got, "not asked") {
				t.Errorf("comment:\n%s", got)
			}
		})
	}

	t.Run("a missing body file fails", func(t *testing.T) {
		f := purposeFake(t)
		comment, _ := commentFiles(t)
		args := jevArgs(t, f.srv, "two-features.diff", "--comment", comment, "--body", filepath.Join(t.TempDir(), "missing.md"))
		if _, err := runJEV(t, args...); err == nil || !strings.Contains(err.Error(), "missing.md") {
			t.Errorf("err = %v, want the missing body named", err)
		}
	})
}

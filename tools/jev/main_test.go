package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"

	"strings"
	"sync/atomic"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/jev"
	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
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
		"--api", srv.URL,
		"--title", "Shorts reads", "--body", filepath.Join(root, "testdata", "jev", "body.md")}, extra...)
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
		mustJEV(t, jevArgs(t, srv, "page-text.diff", "--comment", comment, "--bank", pageBankFile(t))...)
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

type fakeBlocking struct {
	srv  *httptest.Server
	hits atomic.Int32
	runs atomic.Int32
}

func fakeRuns(t *testing.T, status int, runs ...string) *fakeBlocking {
	t.Helper()
	f := &fakeBlocking{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.hits.Add(1)
		if status != http.StatusOK {
			w.WriteHeader(status)
			return
		}
		var req struct {
			Questions map[string]any `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		answers := map[string]any{}
		model := "jev-1.14.0"
		for id := range req.Questions {
			choice, confidence := "conforms", 0.9
			if id == "PR-001" {
				n := int(f.runs.Add(1))
				choice, confidence = runs[(n-1)%len(runs)], 0.5+0.1*float64((n-1)%3+1)
				model = fmt.Sprintf("jev-1.14.%d", (n-1)%3+1)
			}
			answers[id] = map[string]any{"type": "choice", "choice": choice, "confidence": confidence}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": model, "answers": answers})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func commentFiles(t *testing.T) (comment, blocked string) {
	t.Helper()
	dir := t.TempDir()
	return filepath.Join(dir, "comment.md"), filepath.Join(dir, "blocked")
}

func readComment(t *testing.T, file string) string {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestOneThing(t *testing.T) {
	for _, fixture := range []string{"two-features.diff", "rename.diff"} {
		t.Run(fixture+" asks PR-001 in 3 separate requests and comments each answer", func(t *testing.T) {
			f := fakeRuns(t, http.StatusOK, "conforms")
			comment, _ := commentFiles(t)
			out := mustJEV(t, jevArgs(t, f.srv, fixture, "--comment", comment)...)
			body := readComment(t, comment)
			if f.hits.Load() != 3 || !strings.Contains(out, "asking jev-latest: PR-001\n") {
				t.Errorf("%d calls, output:\n%s", f.hits.Load(), out)
			}
			for _, want := range []string{"| PR-001 v2 |", "`conforms` 0.60 jev-1.14.1", "`conforms` 0.70 jev-1.14.2", "`conforms` 0.80 jev-1.14.3"} {
				if !strings.Contains(body, want) {
					t.Errorf("comment is missing %q:\n%s", want, body)
				}
			}
		})
	}

	t.Run("the blocking requests skip the cache", func(t *testing.T) {
		f := fakeRuns(t, http.StatusOK, "conforms")
		args := jevArgs(t, f.srv, "page-text.diff")
		mustJEV(t, args...)
		mustJEV(t, args...)
		if f.hits.Load() != 1+3+3 {
			t.Errorf("%d calls, want the page questions once (then cached) and PR-001 3 times per run", f.hits.Load())
		}
	})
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
		{"2 of 3 violations block", http.StatusOK, []string{"violation", "conforms", "violation"}, false, true, "`violation` 0.60 jev-1.14.1; `conforms` 0.70 jev-1.14.2; `violation` 0.80 jev-1.14.3"},
		{"1 of 3 violations does not block", http.StatusOK, []string{"violation", "not_applicable", "insufficient_context"}, false, false, "JEV answers, advisory"},
		{"insufficient context never blocks", http.StatusOK, []string{"insufficient_context", "insufficient_context", "violation"}, false, false, "JEV answers, advisory"},
		{"jev-override passes a block and says so", http.StatusOK, []string{"violation", "violation", "violation"}, true, false, "**PR-001 overridden**"},
		{"an API error reports and does not block", http.StatusUnauthorized, nil, false, false, "HTTP 401"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := fakeRuns(t, c.status, c.runs...)
			comment, blocked := commentFiles(t)
			args := jevArgs(t, f.srv, "two-features.diff", "--comment", comment, "--blocked", blocked)
			if c.override {
				args = append(args, "--override")
			}
			out := mustJEV(t, args...)
			if body := readComment(t, comment); !strings.Contains(body, c.comment) {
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
		f := fakeRuns(t, http.StatusOK, "violation")
		comment, blocked := commentFiles(t)
		args := jevArgs(t, f.srv, "two-features.diff", "--comment", comment, "--blocked", blocked, "--env", filepath.Join(ignoringRepo(t), ".env"))
		t.Setenv("TYPESAFE_API_KEY", "")
		mustJEV(t, args...)
		if body := readComment(t, comment); !strings.Contains(body, "no answers") || !strings.Contains(body, "never fails the check") {
			t.Errorf("comment:\n%s", body)
		}
		if _, err := os.Stat(blocked); !os.IsNotExist(err) || f.hits.Load() != 0 {
			t.Errorf("wrote a blocked file or made %d calls without a key", f.hits.Load())
		}
	})

	t.Run("new commits removing the override say so in the comment", func(t *testing.T) {
		f := fakeRuns(t, http.StatusOK, "violation")
		comment, blocked := commentFiles(t)
		mustJEV(t, jevArgs(t, f.srv, "two-features.diff", "--comment", comment, "--blocked", blocked, "--override-removed")...)
		if body := readComment(t, comment); !strings.Contains(body, "`jev-override` label was removed. Set it again") || !strings.Contains(body, "**PR-001 blocks**") {
			t.Errorf("comment:\n%s", body)
		}
	})

	t.Run("without --comment a block fails the command for the writing agent", func(t *testing.T) {
		f := fakeRuns(t, http.StatusOK, "violation", "violation", "conforms")
		if _, err := runJEV(t, jevArgs(t, f.srv, "two-features.diff")...); err == nil || !strings.Contains(err.Error(), "PR-001 blocks") {
			t.Errorf("err = %v, want PR-001 blocks", err)
		}
	})
}

func TestFailsLoudly(t *testing.T) {
	t.Run("a possible secret fails with its file, line and pattern, never the text", func(t *testing.T) {
		f := fakeRuns(t, http.StatusOK, "conforms")
		fakeAWS := "AKIA" + strings.Repeat("Q", 16)
		diff := filepath.Join(t.TempDir(), "secret.diff")
		text := "diff --git a/internal/x/x.go b/internal/x/x.go\n--- a/internal/x/x.go\n+++ b/internal/x/x.go\n@@ -10,2 +10,3 @@\n package x\n+var id = \"" + fakeAWS + "\"\n"
		if err := os.WriteFile(diff, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		comment, blocked := commentFiles(t)
		args := jevArgs(t, f.srv, "two-features.diff", "--comment", comment, "--blocked", blocked)
		args = append(args, "--diff", diff)
		out, err := runJEV(t, args...)
		want := "possible secret in the diff: internal/x/x.go:11 (AWS access key ID)"
		if err == nil || err.Error() != want {
			t.Errorf("err = %v, want %q", err, want)
		}
		body := readComment(t, comment)
		if !strings.Contains(body, want) || !strings.Contains(body, "This fails the check.") {
			t.Errorf("comment:\n%s", body)
		}
		if strings.Contains(out+body, fakeAWS) || f.hits.Load() != 0 {
			t.Errorf("printed the matched text or made %d calls", f.hits.Load())
		}
	})

	t.Run("a broken question bank fails, not just warns", func(t *testing.T) {
		f := fakeRuns(t, http.StatusOK, "conforms")
		comment, _ := commentFiles(t)
		args := append(jevArgs(t, f.srv, "two-features.diff", "--comment", comment), "--bank", filepath.Join(t.TempDir(), "missing.json"))
		if _, err := runJEV(t, args...); err == nil {
			t.Error("a missing question bank succeeded")
		}
	})
}

func ignoringRepo(t *testing.T) string {
	t.Helper()
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	if out, err := testexec.Command(t, "git", "-C", dir, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(".env\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func fakeConfidence(t *testing.T, runs ...jev.Run) *httptest.Server {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Questions map[string]any `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		answers := map[string]any{}
		for id := range req.Questions {
			run := jev.Run{Choice: "conforms", Confidence: 0.9}
			if id == "PR-001" {
				run = runs[int(n.Add(1)-1)%len(runs)]
			}
			answer := map[string]any{"type": "choice", "choice": run.Choice}
			if !run.NoConfidence {
				answer["confidence"] = run.Confidence
			}
			answers[id] = answer
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "jev-1.14.0", "answers": answers})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestConfidentBlock(t *testing.T) {
	v := func(confidence float64) jev.Run { return jev.Run{Choice: "violation", Confidence: confidence} }
	low := []jev.Run{v(0.41), {Choice: "conforms", Confidence: 0.35}, v(0.40)}

	t.Run("violations under 0.6 pass and the comment says possible violation with the table", func(t *testing.T) {
		comment, blocked := commentFiles(t)
		out := mustJEV(t, jevArgs(t, fakeConfidence(t, low...), "two-features.diff", "--comment", comment, "--blocked", blocked)...)
		body := readComment(t, comment)
		for _, want := range []string{"JEV answers, possible violation (", "**PR-001 possible violation**",
			"`violation` 0.41 jev-1.14.0; `conforms` 0.35 jev-1.14.0; `violation` 0.40 jev-1.14.0"} {
			if !strings.Contains(body, want) {
				t.Errorf("comment is missing %q:\n%s", want, body)
			}
		}
		if _, err := os.Stat(blocked); !os.IsNotExist(err) {
			t.Error("wrote a blocked file for violations under 0.6")
		}
		if !strings.Contains(out, "PR-001 possible violation: most answers are violation, but fewer than 2 have confidence 0.6 or more\n") {
			t.Errorf("output does not name the possible violation:\n%s", out)
		}
	})

	t.Run("without --comment violations under 0.6 do not fail the command", func(t *testing.T) {
		if out, err := runJEV(t, jevArgs(t, fakeConfidence(t, low...), "two-features.diff")...); err != nil {
			t.Errorf("err = %v, want success\n%s", err, out)
		}
	})

	t.Run("2 violations at 0.6 or more block", func(t *testing.T) {
		comment, blocked := commentFiles(t)
		out := mustJEV(t, jevArgs(t, fakeConfidence(t, v(0.6), v(0.59), v(0.6)), "two-features.diff", "--comment", comment, "--blocked", blocked)...)
		if ids, err := os.ReadFile(blocked); string(ids) != "PR-001\n" {
			t.Errorf("blocked file %q, %v; want PR-001", ids, err)
		}
		if body := readComment(t, comment); !strings.Contains(body, "**PR-001 blocks**") || strings.Contains(body+out, "possible violation") {
			t.Errorf("want a block, not a possible violation; output:\n%s\ncomment:\n%s", out, body)
		}
		for _, want := range []string{"PR-001 blocks: most answers are violation with confidence 0.6 or more\n",
			"violation 0.60, violation 0.59, violation 0.60"} {
			if !strings.Contains(out, want) {
				t.Errorf("output is missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("violations with no confidence block, and the output says no confidence", func(t *testing.T) {
		none := jev.Run{Choice: "violation", NoConfidence: true}
		comment, blocked := commentFiles(t)
		out := mustJEV(t, jevArgs(t, fakeConfidence(t, none, v(0.3), none), "two-features.diff", "--comment", comment, "--blocked", blocked)...)
		if ids, err := os.ReadFile(blocked); string(ids) != "PR-001\n" {
			t.Errorf("blocked file %q, %v; want PR-001", ids, err)
		}
		if !strings.Contains(out, "violation no confidence, violation 0.30, violation no confidence") {
			t.Errorf("output does not show each answer's confidence:\n%s", out)
		}
		if !strings.Contains(out, "\nJEV gave no confidence for some answers. A violation with no confidence counts as 0.6 or more.\n") {
			t.Errorf("output does not say how a missing confidence counts:\n%s", out)
		}
		if body := readComment(t, comment); !strings.Contains(body, "`violation` no confidence jev-1.14.0; `violation` 0.30 jev-1.14.0") {
			t.Errorf("comment:\n%s", body)
		}
	})
}

func TestAdvisoryConfidence(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		var req struct {
			Questions map[string]any `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		answers := map[string]any{}
		for id := range req.Questions {
			answers[id] = map[string]any{"type": "choice", "choice": "conforms", "confidence": 0.9}
		}
		answers["PAGE-001"] = map[string]any{"type": "choice", "choice": "violation"}
		answers["PAGE-002"] = map[string]any{"type": "choice", "choice": "conforms", "confidence": 0.599}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "jev-1.14.0", "answers": answers})
	}))
	t.Cleanup(srv.Close)
	row := func(out, id string) string {
		for line := range strings.SplitSeq(out, "\n") {
			if strings.HasPrefix(line, id+" v1 ") {
				return line
			}
		}
		return ""
	}
	cache := t.TempDir()
	for _, run := range []string{"first run", "cache hit"} {
		t.Run(run+": an advisory answer shows no confidence, and 0.599 as 0.59", func(t *testing.T) {
			comment, _ := commentFiles(t)
			out := mustJEV(t, append(jevArgs(t, srv, "page-text.diff", "--bank", pageBankFile(t), "--comment", comment), "--cache", cache)...)
			if line := row(out, "PAGE-001"); !strings.Contains(line, "  no confidence  ") {
				t.Errorf("PAGE-001 row %q, want no confidence\n%s", line, out)
			}
			if line := row(out, "PAGE-002"); !strings.Contains(line, "  0.59  ") {
				t.Errorf("PAGE-002 row %q, want 0.59\n%s", line, out)
			}
			body := readComment(t, comment)
			for _, want := range []string{"| `violation` | no confidence | jev-1.14.0 |", "| `conforms` | 0.59 | jev-1.14.0 |"} {
				if !strings.Contains(body, want) {
					t.Errorf("comment is missing %q:\n%s", want, body)
				}
			}
			if strings.Contains(out+body, "0.60") || strings.Contains(out+body, "counts as") {
				t.Errorf("shows 0.60, or a note meant for blocking answers:\n%s\n%s", out, body)
			}
			if cached := strings.Contains(body, "Served from the cache."); cached != (run == "cache hit") || hits.Load() != 1 {
				t.Errorf("cached %v after %d requests; want the second run served from the cache", cached, hits.Load())
			}
		})
	}
}

func TestConfidentBlockKeepsThePurposeRules(t *testing.T) {
	v := func(confidence float64) jev.Run { return jev.Run{Choice: "violation", Confidence: confidence} }

	t.Run("2 of 3 confident violations block with the stated purpose read", func(t *testing.T) {
		comment, blocked := commentFiles(t)
		out := mustJEV(t, jevArgs(t, fakeConfidence(t, v(0.9), v(0.4), v(0.6)), "two-features.diff", "--comment", comment, "--blocked", blocked)...)
		if ids, err := os.ReadFile(blocked); string(ids) != "PR-001\n" {
			t.Errorf("blocked file %q, %v; want PR-001\n%s", ids, err, out)
		}
		if body := readComment(t, comment); !strings.Contains(body, "| PR-001 v2 |") ||
			!strings.Contains(body, "**PR-001 blocks**: most answers are `violation` with confidence 0.6 or more") {
			t.Errorf("comment:\n%s", body)
		}
	})

	t.Run("jev-override passes a confident block and says so", func(t *testing.T) {
		comment, blocked := commentFiles(t)
		out := mustJEV(t, jevArgs(t, fakeConfidence(t, v(0.9)), "two-features.diff", "--comment", comment, "--blocked", blocked, "--override")...)
		if _, err := os.Stat(blocked); !os.IsNotExist(err) {
			t.Error("wrote a blocked file with jev-override set")
		}
		if !strings.Contains(out, "PR-001 would block; overridden by jev-override: most answers are violation with confidence 0.6 or more\n") {
			t.Errorf("output:\n%s", out)
		}
		if body := readComment(t, comment); !strings.Contains(body, "JEV answers, overridden (") || !strings.Contains(body, "**PR-001 overridden**") {
			t.Errorf("comment:\n%s", body)
		}
	})

	t.Run("no stated purpose still fails, even when the answers would only be a possible violation", func(t *testing.T) {
		var hits atomic.Int32
		fake := fakeConfidence(t, v(0.4))
		counting := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			fake.Config.Handler.ServeHTTP(w, r)
		}))
		t.Cleanup(counting.Close)
		comment, blocked := commentFiles(t)
		_, err := runJEV(t, jevArgs(t, counting, "two-features.diff", "--comment", comment, "--blocked", blocked, "--body", "")...)
		if err == nil || !strings.Contains(err.Error(), jev.ErrNoPurpose.Error()) || hits.Load() != 0 {
			t.Errorf("err = %v after %d requests; want a no-purpose failure before JEV is asked", err, hits.Load())
		}
		if body := readComment(t, comment); !strings.Contains(body, "This fails the check.") || strings.Contains(body, "possible violation") {
			t.Errorf("comment:\n%s", body)
		}
	})
}

package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/jev"
	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

func TestMain(m *testing.M) { testexec.Main(m) }

type fakeJEV struct {
	srv  *httptest.Server
	hits atomic.Int32
}

func newFake(t *testing.T) *fakeJEV {
	t.Helper()
	f := &fakeJEV{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := f.hits.Add(1)
		var req struct {
			State     map[string]string `json:"state"`
			Questions map[string]any    `json:"questions"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.Questions) != 1 || req.Questions["PR-001"] == nil {
			t.Errorf("asked %v, want PR-001 alone", req.Questions)
		}
		choice := "conforms"
		switch {
		case strings.Contains(req.State["purpose"], "two things"):
			choice = "violation"
		case strings.Contains(req.State["purpose"], "flaky") && n%3 == 0:
			choice = "violation"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"model": "jev-1.14.0", "answers": map[string]any{
			"PR-001": map[string]any{"type": "choice", "choice": choice, "confidence": 0.9}}})
	}))
	t.Cleanup(f.srv.Close)
	return f
}

var sha = strings.Repeat("a", 40)

func setup(t *testing.T, cases ...Case) []string {
	t.Helper()
	dir := t.TempDir()
	diffs := filepath.Join(dir, "diffs")
	if err := os.Mkdir(diffs, 0o755); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "jev", "two-features.diff"))
	if err != nil {
		t.Fatal(err)
	}
	for i := range cases {
		if cases[i].Diffs == nil {
			cases[i].Diffs = []Pinned{{Base: sha, Head: sha}}
		}
		if err := os.WriteFile(filepath.Join(diffs, cases[i].Name+".diff"), fixture, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	b, err := json.Marshal(cases)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "cases.json")
	if err := os.WriteFile(file, b, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv(jev.KeyName, "fake-key-for-tests")
	root := filepath.Join("..", "..", "..")
	return []string{"--cases", file, "--diffs", diffs,
		"--bank", filepath.Join(root, "docs", "jev", "questions.json"),
		"--glossary", filepath.Join(root, "GLOSSARY.md")}
}

func bench(t *testing.T, f *fakeJEV, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(append(args, "--api", f.srv.URL), &out)
	return out.String(), err
}

func TestBench(t *testing.T) {
	t.Run("every answer right passes and prints each answer", func(t *testing.T) {
		f := newFake(t)
		args := setup(t,
			Case{Name: "one", Expect: "conforms", Title: "One", Body: "## Why\nOne thing.\n"},
			Case{Name: "glued", Expect: "violation", Title: "Glued", Body: "## Why\ntwo things at once.\n"})
		out, err := bench(t, f, args...)
		if err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		if f.hits.Load() != 6 {
			t.Errorf("%d requests, want 3 per case", f.hits.Load())
		}
		for _, want := range []string{
			"| one | conforms | `conforms` 0.90 | `conforms` 0.90 | `conforms` 0.90 | 3 of 3 |",
			"| glued | violation | `violation` 0.90 | `violation` 0.90 | `violation` 0.90 | 3 of 3 |",
			"6 of 6 answers right",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("output is missing %q:\n%s", want, out)
			}
		}
		if strings.Index(out, "| one |") > strings.Index(out, "| glued |") {
			t.Errorf("cases are not in file order:\n%s", out)
		}
	})

	t.Run("one wrong answer fails and is marked", func(t *testing.T) {
		f := newFake(t)
		args := setup(t, Case{Name: "flaky", Expect: "conforms", Title: "Flaky", Body: "## Why\nflaky.\n"})
		out, err := bench(t, f, args...)
		if err == nil || !strings.Contains(err.Error(), "1 of 3 answers wrong") {
			t.Errorf("err = %v, want 1 of 3 answers wrong\n%s", err, out)
		}
		if !strings.Contains(out, "**`violation` 0.90**") || !strings.Contains(out, "| 2 of 3 |") {
			t.Errorf("the wrong answer is not marked:\n%s", out)
		}
	})

	t.Run("no key fails before any request", func(t *testing.T) {
		f := newFake(t)
		args := setup(t, Case{Name: "one", Expect: "conforms", Title: "One", Body: "## Why\nOne thing.\n"})
		t.Setenv(jev.KeyName, "")
		if _, err := bench(t, f, args...); err == nil || !strings.Contains(err.Error(), jev.KeyName) || f.hits.Load() != 0 {
			t.Errorf("err = %v after %d requests, want a missing key before any", err, f.hits.Load())
		}
	})

	t.Run("a JEV error fails the bench", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusUnauthorized) }))
		t.Cleanup(srv.Close)
		args := setup(t, Case{Name: "one", Expect: "conforms", Title: "One", Body: "## Why\nOne thing.\n"})
		var out bytes.Buffer
		if err := run(append(args, "--api", srv.URL), &out); err == nil || !strings.Contains(err.Error(), "one: ") {
			t.Errorf("err = %v, want the case's JEV error", err)
		}
	})

	for _, c := range []struct {
		name string
		bc   Case
		want string
	}{
		{"a case with no Why", Case{Name: "nowhy", Expect: "conforms", Title: "T", Body: "## What changed\nx\n"}, "nowhy states no purpose"},
		{"an expected answer that is not conforms or violation", Case{Name: "odd", Expect: "not_applicable", Title: "T", Body: "## Why\nx\n"}, "odd expects \"not_applicable\""},
		{"a diff that is not pinned to a commit", Case{Name: "loose", Expect: "conforms", Title: "T", Body: "## Why\nx\n", Diffs: []Pinned{{Base: "main", Head: sha}}}, "loose: base and head must be full commit SHAs"},
		{"a case with no diffs", Case{Name: "empty", Expect: "conforms", Title: "T", Body: "## Why\nx\n", Diffs: []Pinned{}}, "empty has no diffs"},
	} {
		t.Run(c.name+" is refused", func(t *testing.T) {
			f := newFake(t)
			args := setup(t, c.bc)
			want := c.want
			if _, err := bench(t, f, args...); err == nil || !strings.Contains(err.Error(), want) || f.hits.Load() != 0 {
				t.Errorf("err = %v after %d requests, want %q before any", err, f.hits.Load(), want)
			}
		})
	}

	t.Run("a missing diff file is named", func(t *testing.T) {
		f := newFake(t)
		args := setup(t, Case{Name: "one", Expect: "conforms", Title: "One", Body: "## Why\nOne thing.\n"})
		args = append(args, "--diffs", t.TempDir())
		if _, err := bench(t, f, args...); err == nil || !strings.Contains(err.Error(), "one.diff") {
			t.Errorf("err = %v, want one.diff named", err)
		}
	})
}

func TestCases(t *testing.T) {
	b, err := os.ReadFile("cases.json")
	if err != nil {
		t.Fatal(err)
	}
	cases, err := parseCases(b)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, c := range cases {
		counts[c.Expect]++
	}
	if counts["conforms"] < 6 || counts["violation"] < 4 {
		t.Errorf("cases expect %v; want at least 6 real pull requests that conform and 4 mixed ones", counts)
	}
}

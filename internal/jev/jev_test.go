package jev_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/jev"
)

func readFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func bank(t *testing.T) []jev.Question {
	t.Helper()
	b, err := jev.LoadBank(filepath.Join("..", "..", "docs", "jev", "questions.json"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestBank(t *testing.T) {
	b := bank(t)
	if len(b) < 3 || len(b) > 5 {
		t.Fatalf("bank has %d questions, want 3 to 5", len(b))
	}
	for _, q := range b {
		if q.ID == "" || q.Property == "" || q.Instructions == "" || len(q.Paths) == 0 || q.Version < 1 {
			t.Errorf("%+v is missing an ID, property, instructions, paths or version", q)
		}
		var keys []string
		for k := range q.Criteria {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		if want := []string{"conforms", "insufficient_context", "not_applicable", "violation"}; !slices.Equal(keys, want) {
			t.Errorf("%s choices are %v, want %v", q.ID, keys, want)
		}
	}
}

func TestLoadBankRefuses(t *testing.T) {
	for name, body := range map[string]string{
		"duplicate ID":  `[{"id":"A","version":1,"property":"p","paths":["x"],"instructions":"i","criteria":{"conforms":"a","violation":"b","not_applicable":"c","insufficient_context":"d"}},{"id":"A","version":1,"property":"p","paths":["x"],"instructions":"i","criteria":{"conforms":"a","violation":"b","not_applicable":"c","insufficient_context":"d"}}]`,
		"extra choice":  `[{"id":"A","version":1,"property":"p","paths":["x"],"instructions":"i","criteria":{"conforms":"a","violation":"b","not_applicable":"c","insufficient_context":"d","maybe":"e"}}]`,
		"no paths":      `[{"id":"A","version":1,"property":"p","paths":[],"instructions":"i","criteria":{"conforms":"a","violation":"b","not_applicable":"c","insufficient_context":"d"}}]`,
		"no version":    `[{"id":"A","property":"p","paths":["x"],"instructions":"i","criteria":{"conforms":"a","violation":"b","not_applicable":"c","insufficient_context":"d"}}]`,
		"unknown field": `[{"id":"A","version":1,"property":"p","paths":["x"],"instructions":"i","criteria":{"conforms":"a","violation":"b","not_applicable":"c","insufficient_context":"d"},"weight":2}]`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "q.json")
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if _, err := jev.LoadBank(path); err == nil {
				t.Fatal("LoadBank accepted it")
			}
		})
	}
}

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		pattern, path string
		want          bool
	}{
		{"internal/page/**", "internal/page/templates/post.tmpl", true},
		{"internal/page/**", "internal/page/page.go", true},
		{"internal/page/**", "internal/pages/x.go", false},
		{"internal/page/*.tmpl", "internal/page/a/b.tmpl", false},
		{"**/*.tmpl", "internal/page/a/b.tmpl", true},
		{"internal/store/*.go", "internal/store/query.go", true},
	} {
		if got := jev.Match(c.pattern, c.path); got != c.want {
			t.Errorf("Match(%q, %q) = %v, want %v", c.pattern, c.path, got, c.want)
		}
	}
}

func TestBuild(t *testing.T) {
	glossary := readFile(t, filepath.Join("..", "..", "GLOSSARY.md"))

	t.Run("a diff touching the page's text asks only the questions whose paths match", func(t *testing.T) {
		other := jev.Question{ID: "STORE-001", Version: 1, Property: "p", Paths: []string{"internal/store/schema.go"}, Instructions: "i",
			Criteria: map[string]string{"conforms": "a", "violation": "b", "not_applicable": "c", "insufficient_context": "d"}}
		b := append(bank(t), other)
		req, err := jev.Build(b, readFile(t, filepath.Join("..", "..", "testdata", "jev", "page-text.diff")), glossary)
		if err != nil {
			t.Fatal(err)
		}
		if req == nil {
			t.Fatal("no request for a diff touching internal/page")
		}
		if req.Model != "jev-latest" {
			t.Errorf("model %q, want jev-latest", req.Model)
		}
		if _, ok := req.Questions["STORE-001"]; ok {
			t.Error("asked STORE-001, whose paths the diff does not touch")
		}
		if len(req.Questions) != len(b)-1 || len(req.Asked) != len(req.Questions) {
			t.Errorf("asked %d questions, want %d", len(req.Questions), len(b)-1)
		}
		for id, q := range req.Questions {
			if q.Type != "choice" || len(q.Criteria) != 4 {
				t.Errorf("%s sent as %q with %d choices", id, q.Type, len(q.Criteria))
			}
		}
		if !strings.Contains(req.State.Diff, "internal/page/templates/post.tmpl") {
			t.Error("state is missing the page diff")
		}
		if strings.Contains(req.State.Diff, "internal/store/query.go") {
			t.Error("state holds a file no asked question applies to")
		}
		if req.State.Glossary != glossary {
			t.Error("state is missing the glossary")
		}
	})

	t.Run("a diff matching no question sends nothing", func(t *testing.T) {
		req, err := jev.Build(bank(t), readFile(t, filepath.Join("..", "..", "testdata", "jev", "no-page.diff")), glossary)
		if err != nil {
			t.Fatal(err)
		}
		if req != nil {
			t.Fatalf("built a request with %d questions", len(req.Questions))
		}
	})
}

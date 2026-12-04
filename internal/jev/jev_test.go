package jev_test

import (
	"fmt"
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

func pageBank(t *testing.T) []jev.Question {
	t.Helper()
	return slices.DeleteFunc(bank(t), func(q jev.Question) bool { return !strings.HasPrefix(q.ID, "PAGE-") })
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
		b := append(pageBank(t), other)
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
		req, err := jev.Build(pageBank(t), readFile(t, filepath.Join("..", "..", "testdata", "jev", "no-page.diff")), glossary)
		if err != nil {
			t.Fatal(err)
		}
		if req != nil {
			t.Fatalf("built a request with %d questions", len(req.Questions))
		}
	})
}

func TestOneThing(t *testing.T) {
	glossary := readFile(t, filepath.Join("..", "..", "GLOSSARY.md"))
	var pr *jev.Question
	for _, q := range bank(t) {
		if q.ID == "PR-001" {
			pr = &q
		}
	}
	if pr == nil || !slices.Equal(pr.Paths, []string{"**"}) || !pr.Blocking {
		t.Fatalf("PR-001 = %+v, want a blocking question on every path", pr)
	}
	for _, q := range bank(t) {
		if q.ID != "PR-001" && q.Blocking {
			t.Errorf("%s is blocking; only PR-001 may block before it meets #17's bar", q.ID)
		}
	}

	for _, fixture := range []string{"two-features.diff", "rename.diff", "no-page.diff"} {
		t.Run(fixture+" is asked PR-001 with every file as state", func(t *testing.T) {
			diff := readFile(t, filepath.Join("..", "..", "testdata", "jev", fixture))
			req, err := jev.Build(bank(t), diff, glossary)
			if err != nil {
				t.Fatal(err)
			}
			if req == nil {
				t.Fatal("no request")
			}
			if _, ok := req.Questions["PR-001"]; !ok {
				t.Errorf("asked %v, want PR-001", req.Questions)
			}
			if _, ok := req.Questions["PAGE-001"]; ok {
				t.Error("asked PAGE-001 of a diff that does not touch internal/page")
			}
			if strings.TrimSpace(req.State.Diff) != strings.TrimSpace(diff) || req.Summarized {
				t.Errorf("state is not the whole diff:\n%s", req.State.Diff)
			}
		})
	}

	t.Run("an empty diff sends nothing", func(t *testing.T) {
		req, err := jev.Build(bank(t), "", glossary)
		if err != nil || req != nil {
			t.Fatalf("Build(empty) = %v, %v", req, err)
		}
	})
}

func TestSummary(t *testing.T) {
	glossary := readFile(t, filepath.Join("..", "..", "GLOSSARY.md"))
	var diff strings.Builder
	for i := range 40 {
		fmt.Fprintf(&diff, "diff --git a/internal/f%02d.go b/internal/f%02d.go\n--- a/internal/f%02d.go\n+++ b/internal/f%02d.go\n@@ -1,3 +1,3 @@\n", i, i, i, i)
		for j := range 300 {
			fmt.Fprintf(&diff, "-\told%d := %d\n+\tnew%d := %d\n", j, j, j, j)
		}
		diff.WriteString("+\tadded := true\n")
	}
	if diff.Len() <= jev.MaxDiff {
		t.Fatalf("test diff is %d bytes, want over %d", diff.Len(), jev.MaxDiff)
	}
	req, err := jev.Build(bank(t), diff.String(), glossary)
	if err != nil {
		t.Fatal(err)
	}
	if !req.Summarized || len(req.State.Diff) > jev.MaxDiff {
		t.Fatalf("summarized %v, state %d bytes, want a summary of at most %d", req.Summarized, len(req.State.Diff), jev.MaxDiff)
	}
	for i := range 40 {
		if want := fmt.Sprintf("internal/f%02d.go +301 -300", i); !strings.Contains(req.State.Diff, want) {
			t.Errorf("summary is missing %q", want)
		}
	}
	if !strings.Contains(req.State.Diff, "+\tnew0 := 0") || !strings.Contains(req.State.Diff, "lines cut") {
		t.Errorf("summary does not keep the start of each file's hunks and mark the cut:\n%.600s", req.State.Diff)
	}
	if !strings.Contains(req.State.Instruction, "summary") {
		t.Error("the instruction does not say the state may be a summary")
	}
	if c := jev.Comment(&jev.Result{Model: "jev-1.14.0", Summarized: true}, nil); !strings.Contains(c, "judged a summary") {
		t.Errorf("the comment does not say JEV judged a summary:\n%s", c)
	}
}

func TestConfidentViolations(t *testing.T) {
	v := func(confidence float64) jev.Run {
		return jev.Run{Choice: "violation", Confidence: confidence, Model: "jev-1.14.0"}
	}
	ok := func(confidence float64) jev.Run {
		return jev.Run{Choice: "conforms", Confidence: confidence, Model: "jev-1.14.0"}
	}
	pr := func(runs ...jev.Run) jev.Answer {
		return jev.Answer{ID: "PR-001", Version: 1, Property: "p", Choice: runs[0].Choice, Confidence: runs[0].Confidence,
			Model: "jev-1.14.0", Blocking: true, Runs: runs}
	}
	none := jev.Run{Choice: "violation", NoConfidence: true, Model: "jev-1.14.0"}
	advisory := pr(v(0.9), v(0.9), v(0.9))
	advisory.Blocking = false
	for _, c := range []struct {
		name   string
		answer jev.Answer
		status string
	}{
		{"3 confident violations block", pr(v(0.9), v(0.8), v(0.7)), "blocks"},
		{"violations with no confidence count as confident", pr(none, ok(0.9), none), "blocks"},
		{"3 violations under 0.3 are a possible violation", pr(v(0.0), v(0.1), v(0.2)), "possible violation"},
		{"2 violations at confidence 0 are a possible violation", pr(v(0), ok(0.9), v(0)), "possible violation"},
		{"2 violations at exactly 0.6 block", pr(v(0.6), ok(0.9), v(0.6)), "blocks"},
		{"#110's answers are a possible violation", pr(v(0.41), ok(0.35), v(0.40)), "possible violation"},
		{"#106's answers are a possible violation", pr(v(0.49), v(0.41), v(0.35)), "possible violation"},
		{"1 confident violation of 3 violations is a possible violation", pr(v(0.9), v(0.59), v(0.5)), "possible violation"},
		{"violations just under 0.6 do not block", pr(v(0.59), v(0.55), ok(0.9)), "possible violation"},
		{"1 confident violation of 3 answers is advisory", pr(v(0.9), ok(0.9), ok(0.9)), "advisory"},
		{"half the answers is not most", pr(v(0.9), v(0.9), ok(0.9), ok(0.9)), "advisory"},
		{"an advisory question never blocks", advisory, "advisory"},
	} {
		t.Run(c.name, func(t *testing.T) {
			res := &jev.Result{Model: "jev-1.14.0", Answers: []jev.Answer{c.answer}}
			blocked, possible := jev.Blocked(res), jev.Possible(res)
			if got := len(blocked) > 0; got != (c.status == "blocks") {
				t.Errorf("Blocked = %v, want blocking %v", blocked, c.status == "blocks")
			}
			if got := len(possible) > 0; got != (c.status == "possible violation") {
				t.Errorf("Possible = %v, want possible %v", possible, c.status == "possible violation")
			}
			body := jev.Comment(res, nil)
			wants := []string{"JEV answers, " + c.status + " (", "| PR-001 v1 |"}
			if c.status == "possible violation" {
				wants = append(wants, "**PR-001 possible violation**: most answers are `violation`, but fewer than 2 have confidence 0.6 or more, so the check passes.")
			}
			for _, want := range wants {
				if !strings.Contains(body, want) {
					t.Errorf("comment is missing %q:\n%s", want, body)
				}
			}
			if c.status != "blocks" && strings.Contains(body, "**PR-001 blocks**") {
				t.Errorf("comment says PR-001 blocks:\n%s", body)
			}
		})
	}
}

func TestShownConfidence(t *testing.T) {
	for _, c := range []struct {
		run  jev.Run
		want string
	}{
		{jev.Run{Confidence: 0.6}, "0.60"},
		{jev.Run{Confidence: 0.599}, "0.59"},
		{jev.Run{Confidence: 0.5999999999999999}, "0.59"},
		{jev.Run{Confidence: 0.41234}, "0.41"},
		{jev.Run{Confidence: 0.05}, "0.05"},
		{jev.Run{Confidence: 0.7}, "0.70"},
		{jev.Run{Confidence: 1}, "1.00"},
		{jev.Run{Confidence: 0}, "0.00"},
		{jev.Run{NoConfidence: true}, "no confidence"},
	} {
		if got := c.run.Shown(); got != c.want {
			t.Errorf("Run%+v.Shown() = %q, want %q", c.run, got, c.want)
		}
		a := jev.Answer{Confidence: c.run.Confidence, NoConfidence: c.run.NoConfidence}
		if got := a.Shown(); got != c.want {
			t.Errorf("Answer with confidence %v, none %v: Shown() = %q, want %q", a.Confidence, a.NoConfidence, got, c.want)
		}
	}

	t.Run("the comment never shows 0.60 for an answer under 0.6", func(t *testing.T) {
		runs := []jev.Run{{Choice: "violation", Confidence: 0.599, Model: "jev-1.14.0"}, {Choice: "violation", Confidence: 0.596, Model: "jev-1.14.0"},
			{Choice: "conforms", Confidence: 0.9, Model: "jev-1.14.0"}}
		res := &jev.Result{Model: "jev-1.14.0", Answers: []jev.Answer{{ID: "PR-001", Version: 1, Property: "p", Choice: "violation",
			Confidence: 0.599, Model: "jev-1.14.0", Blocking: true, Runs: runs}}}
		body := jev.Comment(res, nil)
		if !strings.Contains(body, "`violation` 0.59 jev-1.14.0; `violation` 0.59 jev-1.14.0; `conforms` 0.90 jev-1.14.0 | 0.59, 0.59, 0.90 |") ||
			strings.Contains(body, "0.60") || !strings.Contains(body, "**PR-001 possible violation**") {
			t.Errorf("comment:\n%s", body)
		}
	})

	t.Run("the comment shows a missing confidence and how it counts", func(t *testing.T) {
		const note = "JEV gave no confidence for some answers. A violation with no confidence counts as 0.6 or more."
		none := jev.Run{Choice: "violation", NoConfidence: true, Model: "jev-1.14.0"}
		scored := jev.Run{Choice: "conforms", Confidence: 0.9, Model: "jev-1.14.0"}
		res := &jev.Result{Model: "jev-1.14.0", Answers: []jev.Answer{{ID: "PR-001", Version: 1, Property: "p", Choice: "violation",
			NoConfidence: true, Model: "jev-1.14.0", Blocking: true, Runs: []jev.Run{none, none, scored}}}}
		body := jev.Comment(res, nil)
		for _, want := range []string{"`violation` no confidence jev-1.14.0; `violation` no confidence jev-1.14.0; `conforms` 0.90 jev-1.14.0 | no confidence, no confidence, 0.90 |",
			"**PR-001 blocks**", "|\n\n" + note + "\n"} {
			if !strings.Contains(body, want) {
				t.Errorf("comment is missing %q:\n%s", want, body)
			}
		}
		if got := jev.Unscored(res); got != note {
			t.Errorf("Unscored = %q, want %q", got, note)
		}
		scoredOnly := &jev.Result{Model: "jev-1.14.0", Answers: []jev.Answer{{ID: "PAGE-001", NoConfidence: true},
			{ID: "PR-001", Blocking: true, Runs: []jev.Run{{Choice: "conforms", Confidence: 0.9}}}}}
		if c := jev.Comment(scoredOnly, nil); strings.Contains(c, "counts as") || jev.Unscored(scoredOnly) != "" || jev.Unscored(nil) != "" {
			t.Errorf("a note on missing confidence when every blocking answer has one:\n%s", c)
		}
	})

	t.Run("the Confidence column shows every confidence the decision used", func(t *testing.T) {
		runs := []jev.Run{{Choice: "violation", Confidence: 0.3, Model: "jev-1.14.0"}, {Choice: "violation", Confidence: 0.9, Model: "jev-1.14.0"},
			{Choice: "violation", Confidence: 0.9, Model: "jev-1.14.0"}}
		a := jev.Answer{ID: "PR-001", Version: 1, Property: "p", Choice: "violation", Confidence: 0.3, Model: "jev-1.14.0", Blocking: true, Runs: runs}
		if got := a.Shown(); got != "0.30, 0.90, 0.90" {
			t.Errorf("Shown() = %q, want 0.30, 0.90, 0.90", got)
		}
		body := jev.Comment(&jev.Result{Model: "jev-1.14.0", Answers: []jev.Answer{a}}, nil)
		if !strings.Contains(body, "| 0.30, 0.90, 0.90 | jev-1.14.0 |") || !strings.Contains(body, "**PR-001 blocks**") {
			t.Errorf("comment:\n%s", body)
		}
	})
}

func TestTwoOfThreeConfident(t *testing.T) {
	run := func(choice string, confidence float64) jev.Run {
		return jev.Run{Choice: choice, Confidence: confidence, Model: "jev-1.14.0"}
	}
	for _, c := range []struct {
		name string
		runs []jev.Run
		want string
	}{
		{"2 confident violations and 1 unsure violation block", []jev.Run{run("violation", 0.6), run("violation", 0.59), run("violation", 0.99)}, "blocks"},
		{"2 confident violations and insufficient context block", []jev.Run{run("violation", 0.7), run("insufficient_context", 0.9), run("violation", 0.8)}, "blocks"},
		{"2 confident violations and not applicable block", []jev.Run{run("not_applicable", 0.99), run("violation", 0.6), run("violation", 0.6)}, "blocks"},
		{"1 confident and 1 unsure violation are a possible violation", []jev.Run{run("violation", 0.95), run("conforms", 0.9), run("violation", 0.5)}, "possible violation"},
		{"1 confident and 2 unsure violations are a possible violation", []jev.Run{run("violation", 0.59), run("violation", 0.6), run("violation", 0.53)}, "possible violation"},
		{"1 confident violation and 2 sure conforms are advisory", []jev.Run{run("conforms", 0.99), run("violation", 0.99), run("conforms", 0.99)}, "advisory"},
		{"1 unsure violation is advisory", []jev.Run{run("violation", 0.4), run("conforms", 0.5), run("conforms", 0.5)}, "advisory"},
		{"confident insufficient context never counts", []jev.Run{run("insufficient_context", 0.99), run("insufficient_context", 0.99), run("violation", 0.99)}, "advisory"},
		{"confident not applicable never counts", []jev.Run{run("not_applicable", 0.99), run("violation", 0.99), run("not_applicable", 0.99)}, "advisory"},
	} {
		t.Run(c.name, func(t *testing.T) {
			res := &jev.Result{Model: "jev-1.14.0", Answers: []jev.Answer{{ID: "PR-001", Version: 2, Property: "p", Choice: c.runs[0].Choice,
				Confidence: c.runs[0].Confidence, Model: "jev-1.14.0", Blocking: true, Runs: c.runs}}}
			blocked, possible := jev.Blocked(res), jev.Possible(res)
			if (len(blocked) > 0) != (c.want == "blocks") || (len(possible) > 0) != (c.want == "possible violation") {
				t.Errorf("Blocked = %v, Possible = %v; want %s", blocked, possible, c.want)
			}
			if body := jev.Comment(res, nil); !strings.Contains(body, "JEV answers, "+c.want+" (") {
				t.Errorf("comment does not say %s:\n%s", c.want, body)
			}
			res.Overridden = true
			if got := jev.Blocked(res); !slices.Equal(got, blocked) {
				t.Errorf("Blocked with jev-override = %v, want %v: the label passes the check, it does not change the verdict", got, blocked)
			}
			if body := jev.Comment(res, nil); (c.want == "blocks") != strings.Contains(body, "**PR-001 overridden**") {
				t.Errorf("overridden comment for %s:\n%s", c.want, body)
			}
		})
	}
}

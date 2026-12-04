// Command bench asks JEV PR-001 about each case in --cases, 3 times as the
// pull request check does, and fails when any answer is not the case's
// expected answer. diffs.sh writes each case's diff from its pinned commits.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/darrelldoesdevops/content-analytics/internal/jev"
)

const usage = "usage: bench --diffs DIR [--cases FILE]"

const question = "PR-001"

// Case is a pull request with the answer PR-001 must give: its title, its
// body's Why section and the pinned commits its diff comes from.
type Case struct {
	Name   string   `json:"name"`
	Expect string   `json:"expect"`
	Title  string   `json:"title"`
	Body   string   `json:"body"`
	Diffs  []Pinned `json:"diffs"`
}

// Pinned is git diff Base Head, limited to Paths when given.
type Pinned struct {
	Base  string   `json:"base"`
	Head  string   `json:"head"`
	Paths []string `json:"paths,omitempty"`
}

var commit = regexp.MustCompile(`^[0-9a-f]{40}$`)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "bench:", err)
		os.Exit(1)
	}
}

func parseCases(b []byte) ([]Case, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var cases []Case
	if err := dec.Decode(&cases); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, c := range cases {
		switch {
		case c.Name == "" || seen[c.Name]:
			return nil, fmt.Errorf("case name %q is empty or repeated", c.Name)
		case c.Expect != "conforms" && c.Expect != "violation":
			return nil, fmt.Errorf("%s expects %q; want conforms or violation", c.Name, c.Expect)
		case jev.Purpose(c.Title, c.Body) == "":
			return nil, fmt.Errorf("%s states no purpose: its body needs a ## Why section", c.Name)
		case len(c.Diffs) == 0:
			return nil, fmt.Errorf("%s has no diffs", c.Name)
		}
		seen[c.Name] = true
		for _, d := range c.Diffs {
			if !commit.MatchString(d.Base) || !commit.MatchString(d.Head) {
				return nil, fmt.Errorf("%s: base and head must be full commit SHAs, got %q and %q", c.Name, d.Base, d.Head)
			}
		}
	}
	return cases, nil
}

type outcome struct {
	runs []jev.Run
	err  error
}

func run(args []string, w io.Writer) error {
	fs := flag.NewFlagSet("bench", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	casesFile := fs.String("cases", "tools/jev/bench/cases.json", "the cases")
	diffs := fs.String("diffs", "", "DIR holding NAME.diff for each case, as diffs.sh writes them")
	bankFile := fs.String("bank", "docs/jev/questions.json", "question bank")
	glossaryFile := fs.String("glossary", "GLOSSARY.md", "glossary sent as reference")
	api := fs.String("api", jev.DefaultURL, "JEV API base URL")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w\n%s", err, usage)
	}
	if *diffs == "" || fs.NArg() > 0 {
		return errors.New(usage)
	}
	b, err := os.ReadFile(*casesFile)
	if err != nil {
		return err
	}
	cases, err := parseCases(b)
	if err != nil {
		return fmt.Errorf("%s: %w", *casesFile, err)
	}
	bank, err := jev.LoadBank(*bankFile)
	if err != nil {
		return err
	}
	bank = slices.DeleteFunc(bank, func(q jev.Question) bool { return q.ID != question })
	glossary, err := os.ReadFile(*glossaryFile)
	if err != nil {
		return err
	}
	reqs := make([]*jev.Request, len(cases))
	for i, c := range cases {
		diff, err := os.ReadFile(filepath.Join(*diffs, c.Name+".diff"))
		if err != nil {
			return err
		}
		req, err := jev.Build(bank, string(diff), string(glossary))
		if err != nil {
			return fmt.Errorf("%s: %w", c.Name, err)
		}
		if req == nil {
			return fmt.Errorf("%s: %s.diff is empty", c.Name, c.Name)
		}
		if err := req.SetPurpose(jev.Purpose(c.Title, c.Body)); err != nil {
			return fmt.Errorf("%s: %w", c.Name, err)
		}
		reqs[i] = req
	}
	if err := jev.CheckURL(*api); err != nil {
		return err
	}
	key := os.Getenv(jev.KeyName)
	if key == "" {
		return fmt.Errorf("no %s in the environment", jev.KeyName)
	}
	client := &jev.Client{URL: *api, Key: key, Attempts: 4}
	outcomes := make([]outcome, len(cases))
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for i := range cases {
		wg.Go(func() {
			sem <- struct{}{}
			defer func() { <-sem }()
			res, err := client.AskAll(reqs[i])
			if err == nil {
				for _, a := range res.Answers {
					if a.ID == question {
						outcomes[i].runs = a.Runs
					}
				}
			}
			outcomes[i].err = err
		})
	}
	wg.Wait()
	return report(w, cases, outcomes)
}

func report(w io.Writer, cases []Case, outcomes []outcome) error {
	var b, wrongs strings.Builder
	b.WriteString("| Case | Expect | Answer 1 | Answer 2 | Answer 3 | Right | Passes |\n|---|---|---|---|---|---|---|\n")
	var errs []error
	var failed []string
	right, total := 0, 0
	for i, c := range cases {
		o := outcomes[i]
		total += jev.Runs
		if o.err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", c.Name, o.err))
			failed = append(failed, c.Name)
			fmt.Fprintf(&b, "| %s | %s | error | | | 0 of %d | no |\n", c.Name, c.Expect, jev.Runs)
			continue
		}
		cells := make([]string, jev.Runs)
		ok := 0
		for j, r := range o.runs {
			cell := fmt.Sprintf("`%s` %.2f", r.Choice, r.Confidence)
			if r.Choice == c.Expect {
				ok++
			} else {
				fmt.Fprintf(&wrongs, "- %s, answer %d: %s, want %s\n", c.Name, j+1, cell, c.Expect)
				cell = "**" + cell + "**"
			}
			if j < len(cells) {
				cells[j] = cell
			}
		}
		right += ok
		passes := "yes"
		if len(o.runs) != jev.Runs {
			errs = append(errs, fmt.Errorf("%s: %d answers, want %d", c.Name, len(o.runs), jev.Runs))
		}
		if len(o.runs) != jev.Runs || 2*ok <= jev.Runs {
			passes = "no"
			failed = append(failed, c.Name)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %d of %d | %s |\n", c.Name, c.Expect, strings.Join(cells, " | "), ok, jev.Runs, passes)
	}
	if wrongs.Len() > 0 {
		b.WriteString("\nWrong answers:\n" + wrongs.String())
	}
	fmt.Fprintf(&b, "\n%d of %d answers right; %d of %d cases pass\n", right, total, len(cases)-len(failed), len(cases))
	if _, err := io.WriteString(w, b.String()); err != nil {
		return err
	}
	if len(failed) > 0 {
		errs = append(errs, fmt.Errorf("%d of %d cases fail: %s", len(failed), len(cases), strings.Join(failed, ", ")))
	}
	return errors.Join(errs...)
}

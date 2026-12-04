// Command jev asks JEV the docs/jev questions whose paths a pull request's
// diff touches and prints the answers, or writes them as one collapsed
// comment with --comment. A blocking question that blocks fails the command,
// or with --comment is written to --blocked, unless --override is set. With
// --comment, only a missing key or a JEV API failure succeeds without answers.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/darrelldoesdevops/content-analytics/internal/jev"
)

const usage = "usage: jev --diff FILE [--title TEXT --body FILE] [--comment FILE [--blocked FILE] [--override-removed]] [--override]"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "jev:", err)
		os.Exit(1)
	}
}

type printer struct {
	w   io.Writer
	err error
}

func (p *printer) printf(format string, args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format, args...)
	}
}

type jevFlags struct {
	diff, bank, glossary, env, cache, api, comment, blocked *string
	title, body                                             *string
	override, overrideRemoved                               *bool
}

func run(args []string, w io.Writer) error {
	out := &printer{w: w}
	if err := jevCommand(args, out); err != nil {
		return err
	}
	return out.err
}

func jevCommand(args []string, out *printer) error {
	fs := flag.NewFlagSet("jev", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	f := jevFlags{
		diff:     fs.String("diff", "", "the pull request's diff, as git diff BASE...HEAD writes it"),
		bank:     fs.String("bank", "docs/jev/questions.json", "question bank"),
		glossary: fs.String("glossary", "GLOSSARY.md", "glossary sent as reference"),
		title:    fs.String("title", "", "the pull request's title"),
		body:     fs.String("body", "", "FILE holding the pull request's body; its ## Why section and the title are the stated purpose"),
		env:      fs.String("env", ".env", "ignored file holding "+jev.KeyName+" when it is not in the environment"),
		cache:    fs.String("cache", "_work/jev", "answer cache"),
		api:      fs.String("api", jev.DefaultURL, "JEV API base URL"),
		comment:  fs.String("comment", "", "write one collapsed pull request comment to FILE and never fail"),
		blocked:  fs.String("blocked", "", "with --comment, write the IDs of blocking questions that block to FILE"),
		override: fs.Bool("override", false, "the jev-override label is set: report a block but do not fail"),
		overrideRemoved: fs.Bool("override-removed", false,
			"new commits removed the jev-override label; say so in the comment"),
	}
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w\n%s", err, usage)
	}
	if fs.NArg() > 0 {
		return errors.New("jev takes no arguments\n" + usage)
	}
	if *f.diff == "" {
		return errors.New("--diff is required\n" + usage)
	}
	req, err := jevRequest(f)
	if err == nil && req == nil {
		out.printf("no question's paths match the diff; nothing sent\n")
		return nil
	}
	var res *jev.Result
	if err == nil {
		ids := make([]string, len(req.Asked))
		for i, q := range req.Asked {
			ids[i] = q.ID
		}
		if req.Summarized {
			out.printf("the diff is over %d bytes; sending a summary\n", jev.MaxDiff)
		}
		out.printf("asking %s: %s\n", jev.Model, strings.Join(ids, ", "))
		res, err = jevAsk(f, req)
		if res != nil {
			res.Summarized, res.Overridden = req.Summarized, *f.override
		}
	}
	blocked := jev.Blocked(res)
	if len(blocked) > 0 {
		verb := "blocks"
		if *f.override {
			verb = "would block; overridden by jev-override"
		}
		out.printf("%s %s: most answers are violation with confidence %g or more\n", strings.Join(blocked, ", "), verb, jev.Confident)
	}
	if possible := jev.Possible(res); len(possible) > 0 {
		out.printf("%s possible violation: most answers are violation, but fewer than %d have confidence %g or more\n",
			strings.Join(possible, ", "), jev.Runs/2+1, jev.Confident)
	}
	if *f.override {
		blocked = nil
	}
	if res != nil {
		tw := tabwriter.NewWriter(out.w, 0, 4, 2, ' ', 0)
		for _, a := range res.Answers {
			confidence := a.Shown()
			if a.Blocking {
				runs := make([]string, len(a.Runs))
				for i, r := range a.Runs {
					runs[i] = r.Choice + " " + r.Shown()
				}
				confidence = strings.Join(runs, ", ")
			}
			_, _ = fmt.Fprintf(tw, "%s v%d\t%s\t%s\t%s\t%s\n", a.ID, a.Version, a.Choice, confidence, a.Model, a.Property)
		}
		_ = tw.Flush()
		if note := jev.Unscored(res); note != "" {
			out.printf("%s\n", note)
		}
	}
	if *f.comment == "" {
		if err == nil && len(blocked) > 0 {
			err = fmt.Errorf("%s blocks", strings.Join(blocked, ", "))
		}
		return err
	}
	body := jev.Comment(res, err)
	if *f.overrideRemoved {
		body += "\nNew commits arrived, so the `jev-override` label was removed. Set it again to override this code.\n"
	}
	if werr := os.WriteFile(*f.comment, []byte(body), 0o644); werr != nil {
		return werr
	}
	if err != nil && !errors.Is(err, jev.ErrUnavailable) {
		return err
	}
	if *f.blocked != "" && len(blocked) > 0 {
		if werr := os.WriteFile(*f.blocked, []byte(strings.Join(blocked, "\n")+"\n"), 0o644); werr != nil {
			return werr
		}
	}
	if err != nil {
		out.printf("no answers: %v\n", err)
	}
	out.printf("wrote %s\n", *f.comment)
	return nil
}

func jevRequest(f jevFlags) (*jev.Request, error) {
	bank, err := jev.LoadBank(*f.bank)
	if err != nil {
		return nil, err
	}
	diff, err := os.ReadFile(*f.diff)
	if err != nil {
		return nil, fmt.Errorf("reading the diff: %w", err)
	}
	glossary, err := os.ReadFile(*f.glossary)
	if err != nil {
		return nil, err
	}
	var body []byte
	if *f.body != "" {
		if body, err = os.ReadFile(*f.body); err != nil {
			return nil, fmt.Errorf("reading the pull request body: %w", err)
		}
	}
	req, err := jev.Build(bank, string(diff), string(glossary))
	if req != nil && err == nil {
		err = req.SetPurpose(jev.Purpose(*f.title, string(body)))
	}
	return req, err
}

func jevAsk(f jevFlags, req *jev.Request) (*jev.Result, error) {
	if err := jev.CheckURL(*f.api); err != nil {
		return nil, err
	}
	if err := jev.ScanRequest(req, ""); err != nil {
		return nil, err
	}
	key := os.Getenv(jev.KeyName)
	if key == "" {
		var err error
		if key, err = jev.LoadKey(*f.env); err != nil {
			return nil, err
		}
	}
	c := &jev.Client{URL: *f.api, Key: key, Cache: *f.cache, Attempts: 4}
	return c.AskAll(req)
}

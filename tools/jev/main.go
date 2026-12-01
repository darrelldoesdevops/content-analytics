// Command jev asks JEV the docs/jev questions whose paths a pull request's
// diff touches and prints the answers, or writes them as one collapsed
// comment with --comment.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"text/tabwriter"

	"github.com/darrelldoesdevops/content-analytics/internal/jev"
)

const usage = "usage: jev [--diff FILE | --base REF] [--comment FILE]"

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
	diff, base, bank, glossary, env, cache, api, comment *string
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
		diff:     fs.String("diff", "", "read the diff from FILE instead of git diff BASE...HEAD"),
		base:     fs.String("base", "origin/main", "git ref the diff is taken against"),
		bank:     fs.String("bank", "docs/jev/questions.json", "question bank"),
		glossary: fs.String("glossary", "GLOSSARY.md", "glossary sent as reference"),
		env:      fs.String("env", ".env", "ignored file holding "+jev.KeyName+" when it is not in the environment"),
		cache:    fs.String("cache", "_work/jev", "answer cache"),
		api:      fs.String("api", jev.DefaultURL, "JEV API base URL"),
		comment:  fs.String("comment", "", "write one collapsed pull request comment to FILE and never fail"),
	}
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%w\n%s", err, usage)
	}
	if fs.NArg() > 0 {
		return errors.New("jev takes no arguments\n" + usage)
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
		out.printf("asking %s: %s\n", jev.Model, strings.Join(ids, ", "))
		res, err = jevAsk(f, req)
	}
	if res != nil {
		tw := tabwriter.NewWriter(out.w, 0, 4, 2, ' ', 0)
		for _, a := range res.Answers {
			_, _ = fmt.Fprintf(tw, "%s v%d\t%s\t%.2f\t%s\t%s\n", a.ID, a.Version, a.Choice, a.Confidence, a.Model, a.Property)
		}
		_ = tw.Flush()
	}
	if *f.comment == "" {
		return err
	}
	if werr := os.WriteFile(*f.comment, []byte(jev.Comment(res, err)), 0o644); werr != nil {
		return werr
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
	var diff []byte
	if *f.diff != "" {
		diff, err = os.ReadFile(*f.diff)
	} else {
		diff, err = exec.Command("git", "diff", "--no-color", "--no-ext-diff", *f.base+"...HEAD").Output()
	}
	if err != nil {
		return nil, fmt.Errorf("reading the diff: %w", err)
	}
	glossary, err := os.ReadFile(*f.glossary)
	if err != nil {
		return nil, err
	}
	return jev.Build(bank, string(diff), string(glossary))
}

func jevAsk(f jevFlags, req *jev.Request) (*jev.Result, error) {
	if err := jev.CheckURL(*f.api); err != nil {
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
	return c.Ask(req)
}

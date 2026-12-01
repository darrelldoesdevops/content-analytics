package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/datarepo"
	"github.com/darrelldoesdevops/content-analytics/internal/fake"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
)

func runPass(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
	fakeDir := fs.String("fake", "", "add the made-up collector over this fixture folder, for example testdata/pass/fake")
	noPush := fs.Bool("no-push", false, "commit what the pass wrote in --data but do not push it")
	if _, err := parse(fs, args, 0); err != nil {
		return err
	}
	var collectors []pass.Collector
	if *fakeDir != "" {
		c, err := fake.New(*fakeDir)
		if err != nil {
			return err
		}
		collectors = append(collectors, c)
	}
	return locked(*data, func() error { return passLocked(*data, collectors, !*noPush, out, now) })
}

func passLocked(data string, collectors []pass.Collector, push bool, out *printer, now func() time.Time) error {
	if err := catchUp(data, push, out); err != nil {
		return err
	}
	if len(collectors) == 0 {
		out.printf("no collectors yet; the pass records itself and rebuilds\n")
	}

	res, err := pass.Run(data, collectors, now)
	if err != nil {
		return err
	}
	if res.Short && len(res.Paths) == 0 {
		out.printf("the Daily pass already ran on %s (finished %s PT, %s); nothing skipped to retry and nothing due that closes before %d:00 tomorrow\n",
			res.Record.Date, clock(&res.Record.FinishedAt), res.Record.Path, pass.FirstSlotHour)
		return nil
	}
	message := "pass " + res.Record.Date
	if res.Short {
		message = "short pass " + now().In(content.Pacific).Format("2006-01-02 15:04")
		out.printf("the Daily pass already ran on %s; this short pass retried skipped sources and read what closes before %d:00 tomorrow\n",
			res.Record.Date, pass.FirstSlotHour)
	}
	for _, s := range res.Record.Sources {
		out.printf("%s\n", sourceLine(res.Record.Date, s))
	}
	out.printf("wrote %s\n", res.RunPath)
	if err := rebuild(out, data); err != nil {
		if serr := save(out, data, push, message, res.Paths...); serr != nil {
			out.printf("%v\n", serr)
		}
		return fmt.Errorf("the Raw reads this pass wrote are kept, but the store did not rebuild: %w", err)
	}
	return save(out, data, push, message, res.Paths...)
}

func catchUp(data string, push bool, out *printer) error {
	var left []string
	for _, dir := range []string{"raw", "runs"} {
		if _, err := os.Stat(filepath.Join(data, dir)); err == nil {
			left = append(left, dir)
		}
	}
	leftovers, err := datarepo.Uncommitted(data, left...)
	if err != nil || len(leftovers) == 0 {
		return pushIfAhead(data, push, out, err)
	}
	kept, damaged, err := pass.Salvage(data, leftovers)
	if err != nil {
		return err
	}
	for _, d := range damaged {
		out.printf("warning: an earlier ca left a file that does not parse; moved it to %s, not committed\n", d)
	}
	if len(kept) > 0 {
		if err := save(out, data, false, "keep Raw reads and run records an earlier ca left uncommitted", kept...); err != nil {
			return err
		}
	}
	return pushIfAhead(data, push, out, nil)
}

func pushIfAhead(data string, push bool, out *printer, err error) error {
	if err != nil {
		return err
	}
	if !push {
		return nil
	}
	line, err := datarepo.PushIfAhead(data)
	if line != "" {
		out.printf("%s\n", line)
	}
	return err
}

func sourceLine(date string, s runs.Source) string {
	if s.Status == runs.Skipped {
		last := "never read"
		if days, ok := s.DaysUnread(date); ok {
			last = fmt.Sprintf("last read %s, %d day(s) unread", s.LastReadOn, days)
		}
		return fmt.Sprintf("%s: skipped: %s; %s", s.Source, s.Reason, last)
	}
	line := fmt.Sprintf("%s: listed %d Posts", s.Source, s.Listed)
	if len(s.NewPosts) > 0 {
		line += fmt.Sprintf(", %d new (%s)", len(s.NewPosts), strings.Join(s.NewPosts, ", "))
	}
	return line + fmt.Sprintf("; %d Check-ins due; %d Raw reads", len(s.Due), len(s.RawReads))
}

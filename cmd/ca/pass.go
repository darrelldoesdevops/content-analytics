package main

import (
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/datarepo"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func init() {
	addCommand("pass", command{
		synopsis: "ca pass [--credentials DIR] [--no-push]",
		note:     "pass: the first pass of a Pacific day is the full pass; later ones retry skipped sources and read only Check-ins newly due or closing before 9:00 tomorrow. " + credentialsUsage,
		line:     10,
		noteLine: 30,
		run:      runPass,
	})
}

func runPass(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
	noPush := fs.Bool("no-push", false, "commit what the pass wrote in --data but do not push it")
	fs.Var(new(folder), "credentials", credentialsUsage)
	var named []func() ([]pass.Collector, error)
	for _, add := range passFlags {
		named = append(named, add(fs))
	}
	if _, err := parse(fs, args, 0); err != nil {
		return err
	}
	var collectors []pass.Collector
	for _, get := range named {
		cs, err := get()
		if err != nil {
			return err
		}
		collectors = append(collectors, cs...)
	}
	return locked(*data, "pass", func() error { return passLocked(*data, collectors, !*noPush, out, now) })
}

const credentialsUsage = "--credentials DIR is the folder holding client_secret*.json, .yt-token.json and .ig-token.json (default: the folder holding --data); a YouTube token refresh writes back there"

type folder string

func (f *folder) String() string { return string(*f) }

func (f *folder) Set(dir string) error {
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return errors.New("not a folder")
	}
	*f = folder(dir)
	return nil
}

func credentialDir(fs *flag.FlagSet) string {
	if dir := fs.Lookup("credentials").Value.String(); dir != "" {
		return dir
	}
	return filepath.Dir(filepath.Clean(fs.Lookup("data").Value.String()))
}

func passLocked(data string, collectors []pass.Collector, push bool, out *printer, now func() time.Time) error {
	db, err := store.OpenRecord(data)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	if err := catchUp(db, data, push, out); err != nil {
		return err
	}
	if len(collectors) == 0 {
		out.printf("no collectors yet; the pass records itself and recomputes\n")
	}

	res, err := pass.Run(db, data, collectors, now)
	if err != nil {
		return err
	}
	if res.Short && len(res.Attempts) == 0 {
		out.printf("the Daily pass already ran on %s (finished %s PT); nothing skipped to retry and nothing newly due or closing before %d:00 tomorrow\n",
			res.Record.Date, clock(&res.Record.FinishedAt), pass.FirstSlotHour)
		return nil
	}
	message := "pass " + res.Record.Date
	if res.Short {
		message = "short pass " + now().In(content.Pacific).Format("2006-01-02 15:04")
		out.printf("the Daily pass already ran on %s; this short pass did:\n", res.Record.Date)
	}
	for _, a := range res.Attempts {
		line := sourceLine(res.Record.Date, a.Source)
		if res.Short {
			line = strings.Replace(line, ":", " ("+strings.ReplaceAll(a.Pass, "_", " ")+"):", 1)
		}
		out.printf("%s\n", line)
		for _, n := range a.Notes {
			out.printf("  note: %s\n", n)
		}
	}
	out.printf("recorded the run in run_records for %s\n", res.Record.Date)
	summary(out, "recomputed", res.Summary)
	return dumpAndSave(out, db, data, push, false, message, res.Paths...)
}

func catchUp(db *sql.DB, data string, push bool, out *printer) error {
	var leftovers []string
	if _, err := os.Stat(filepath.Join(data, "raw")); err == nil {
		if leftovers, err = datarepo.Uncommitted(data, "raw"); err != nil {
			return err
		}
	}
	kept, damaged, err := pass.Salvage(data, leftovers)
	if err != nil {
		return err
	}
	for _, d := range damaged {
		out.printf("warning: an earlier ca left a file that does not parse; moved it to %s, not committed\n", d)
	}
	var archived []string
	for _, rel := range kept {
		known, err := store.Knows(db, rel)
		if err != nil {
			return err
		}
		if known || strings.HasSuffix(rel, ".yaml") {
			archived = append(archived, rel)
			continue
		}
		parts, err := raw.ArchivedParts(data, rel)
		if err == nil {
			_, err = store.Write(db, store.Change{Parts: parts}, time.Now())
		}
		if err != nil {
			dst := filepath.Join(pass.DamagedDir, filepath.FromSlash(rel))
			if merr := os.MkdirAll(filepath.Dir(filepath.Join(data, dst)), 0o755); merr != nil {
				return merr
			}
			if merr := os.Rename(filepath.Join(data, filepath.FromSlash(rel)), filepath.Join(data, dst)); merr != nil {
				return merr
			}
			out.printf("warning: an earlier ca archived %s but the store would not take it (%v); moved it to %s, not committed\n", rel, err, filepath.ToSlash(dst))
			continue
		}
		out.printf("recorded %s, which an earlier ca archived but did not record\n", rel)
		archived = append(archived, rel)
	}
	kept = archived
	dump, err := store.WriteDump(db, data, false)
	if err != nil {
		return err
	}
	if err := save(out, data, false, "keep the store and archived responses an earlier ca left uncommitted", append(kept, dump)...); err != nil {
		return err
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
		last := content.MissingNeverRead.String()
		if days, ok := s.DaysUnread(date); ok {
			last = fmt.Sprintf("last read %s, %d day(s) unread", s.LastReadOn, days)
		}
		return fmt.Sprintf("%s: skipped: %s; %s", s.Source, s.Reason, last)
	}
	line := fmt.Sprintf("%s: listed %d Posts", s.Source, s.Listed)
	if len(s.NewPosts) > 0 {
		line += fmt.Sprintf(", %d new (%s)", len(s.NewPosts), strings.Join(s.NewPosts, ", "))
	}
	return line + fmt.Sprintf("; %d Check-ins due; %d Raw reads; %d archived responses", len(s.Due), s.Reads, len(s.Archived))
}

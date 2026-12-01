// Package runs reads and writes the Daily pass's run records,
// data/runs/<YYYY-MM-DD>.json: one per pass, saying what each source read,
// or that it was skipped and why. A record is written when the day's full
// pass has finished collecting, and rewritten by any short pass that day that
// read something, so a day with a record has had its full pass.
package runs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

type Status string

const (
	Read    Status = "read"
	Skipped Status = "skipped"
)

type DueRead struct {
	Post    string `json:"post"`
	CheckIn string `json:"check_in"`
}

type Source struct {
	Source     string    `json:"source"`
	Status     Status    `json:"status"`
	Reason     string    `json:"reason,omitempty"`
	LastReadOn string    `json:"last_read_on,omitempty"`
	Listed     int       `json:"listed"`
	NewPosts   []string  `json:"new_posts,omitempty"`
	Due        []DueRead `json:"due,omitempty"`
	RawReads   []string  `json:"raw_reads,omitempty"`
}

type Record struct {
	Date        string      `json:"date"`
	StartedAt   time.Time   `json:"started_at"`
	FinishedAt  time.Time   `json:"finished_at"`
	ShortPasses []time.Time `json:"short_passes,omitempty"`
	Sources     []Source    `json:"sources"`
	Path        string      `json:"-"`
}

func Day(t time.Time) string { return t.In(content.Pacific).Format(time.DateOnly) }

func Rel(day string) string { return "runs/" + day + ".json" }

func (s Source) DaysUnread(passDate string) (int, bool) {
	if s.LastReadOn == "" {
		return 0, false
	}
	last, err1 := time.Parse(time.DateOnly, s.LastReadOn)
	pass, err2 := time.Parse(time.DateOnly, passDate)
	if err1 != nil || err2 != nil {
		return 0, false
	}
	return int(pass.Sub(last).Hours() / 24), true
}

func LastRead(records []Record, source string) string {
	last := ""
	for _, r := range records {
		for _, s := range r.Sources {
			if s.Source == source && s.Status == Read && s.LastReadOn > last {
				last = s.LastReadOn
			}
		}
	}
	return last
}

func Write(dataDir string, r Record) (string, error) {
	rel := Rel(r.Date)
	r.Path = rel
	if err := r.check(); err != nil {
		return "", err
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return "", err
	}
	path := filepath.Join(dataDir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	return rel, os.WriteFile(path, append(b, '\n'), 0o644)
}

func Finished(dataDir string, now time.Time) (Record, bool, error) {
	rel := Rel(Day(now))
	b, err := os.ReadFile(filepath.Join(dataDir, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return Record{}, false, nil
	}
	if err != nil {
		return Record{}, false, err
	}
	r, err := parse(b, rel)
	return r, err == nil, err
}

func Load(dataDir string) ([]Record, error) {
	paths, err := filepath.Glob(filepath.Join(dataDir, "runs", "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var out []Record
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			return nil, err
		}
		r, err := parse(b, "runs/"+filepath.Base(p))
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func parse(b []byte, rel string) (Record, error) {
	var r Record
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return Record{}, fmt.Errorf("%s: %w", rel, err)
	}
	r.Path = rel
	if want := strings.TrimSuffix(strings.TrimPrefix(rel, "runs/"), ".json"); r.Date != want {
		return Record{}, fmt.Errorf("%s: date %q does not match the file name", rel, r.Date)
	}
	return r, r.check()
}

func (r Record) check() error {
	if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
		return fmt.Errorf("%s: date: %w", r.Path, err)
	}
	for _, s := range r.Sources {
		if s.Source == "" {
			return fmt.Errorf("%s: a source with no name", r.Path)
		}
		switch s.Status {
		case Read:
		case Skipped:
			if s.Reason == "" {
				return fmt.Errorf("%s: %s is skipped with no reason", r.Path, s.Source)
			}
		default:
			return fmt.Errorf("%s: %s has status %q (want read or skipped)", r.Path, s.Source, s.Status)
		}
		if s.LastReadOn != "" {
			if _, err := time.Parse(time.DateOnly, s.LastReadOn); err != nil {
				return fmt.Errorf("%s: %s last_read_on: %w", r.Path, s.Source, err)
			}
		}
	}
	return nil
}

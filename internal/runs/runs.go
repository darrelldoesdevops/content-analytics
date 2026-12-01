// Package runs holds the Daily pass's run records: one per day, saying what
// each source read, or that it was skipped and why, and every attempt. The
// store keeps them in run_records. A record is written when the day's full
// pass has finished collecting, and rewritten by any short pass that day that
// did something, so a day with a record has had its full pass.
package runs

import (
	"bytes"
	"encoding/json"
	"fmt"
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

// Attempt is one try at one source in one pass that day: the full pass, a
// short pass retrying a skipped source, or a short pass reading Check-ins
// that became due since the full pass or would close before tomorrow's.
type Attempt struct {
	At   time.Time `json:"at"`
	Pass string    `json:"pass"`
	Source
}

const (
	FullPass  = "full"
	RetryPass = "retry"
	LateReads = "late_reads"
)

// Record is one day's Daily pass. Sources is where each source stands after
// the day's last attempt; Attempts keeps every attempt, in order.
type Record struct {
	Date        string      `json:"date"`
	StartedAt   time.Time   `json:"started_at"`
	FinishedAt  time.Time   `json:"finished_at"`
	ShortPasses []time.Time `json:"short_passes,omitempty"`
	Sources     []Source    `json:"sources"`
	Attempts    []Attempt   `json:"attempts,omitempty"`
	Path        string      `json:"-"`
}

func Day(t time.Time) string { return t.In(content.Pacific).Format(time.DateOnly) }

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

// Encode checks a record and turns it into the one-line JSON the store keeps
// in run_records.
func Encode(r Record) ([]byte, error) {
	if err := r.check(); err != nil {
		return nil, err
	}
	return json.Marshal(r)
}

func Decode(b []byte, path string) (Record, error) {
	var r Record
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return Record{}, fmt.Errorf("%s: %w", path, err)
	}
	r.Path = path
	return r, r.check()
}

func (r Record) check() error {
	if _, err := time.Parse(time.DateOnly, r.Date); err != nil {
		return fmt.Errorf("%s: date: %w", r.Path, err)
	}
	sources := append([]Source{}, r.Sources...)
	for _, a := range r.Attempts {
		switch a.Pass {
		case FullPass, RetryPass, LateReads:
		default:
			return fmt.Errorf("%s: attempt at %s has pass %q (want full, retry or late_reads)", r.Path, a.At.Format(time.RFC3339), a.Pass)
		}
		sources = append(sources, a.Source)
	}
	for _, s := range sources {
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

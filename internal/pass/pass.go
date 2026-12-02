// Package pass runs the Daily pass (CONTEXT.md): it asks each source's
// Collector for new Posts, takes only the Raw reads that are due, archives
// each response under data/raw/, and inserts the reads and the pass's
// attempts into the store, which recomputes. The caller dumps the store and
// commits it with the archived responses.
//
// The first pass of a Pacific day is the full pass. Every later pass that day
// is a short pass: it retries only the sources skipped or failed earlier
// today, and reads only the due Check-ins that became due since the full pass
// or whose late-read limit would pass before the next day's first slot. A
// short pass with nothing to do writes nothing.
package pass

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

// FirstSlotHour is the Pacific hour of the LaunchAgent's first daily slot
// (launchd/). A short pass reads whatever would be too late by then.
const FirstSlotHour = 9

// Due is one Post Check-in that has passed its age, is still inside its
// limit, and that no collector read serves, while some number it judges is
// still unread. A Post with no link is never due: no collector can find it.
type Due struct {
	Post    content.Post
	CheckIn content.CheckIn
}

// Response is what a source returned, kept exactly as it arrived. Name is the
// file name it is kept under, for example list.json; an empty Body keeps
// nothing.
type Response struct {
	Name string
	Body []byte
}

// Collector is one source of Raw reads, for example YouTube or TikTok; each
// response it returns is archived as it arrived.
// Source names its raw/<source>/ folder, whose Parser raw.RegisterParser holds.
// List returns the Posts the source can see. Read is asked only for the due
// Check-ins of Posts on its Platforms; for a 24h Check-in it reads the
// Platform's history rather than a read at hour 24. Either may return Skip.
type Collector interface {
	Source() string
	Platforms() []content.Platform
	List(now time.Time) (Response, error)
	Read(now time.Time, due []Due) (Response, error)
}

// SkipError is a source that could not be read this pass, for a reason
// Darrell can act on, such as an expired login.
type SkipError struct{ Reason string }

func (e *SkipError) Error() string { return "skipped: " + e.Reason }

func Skip(reason string) error { return &SkipError{Reason: reason} }

// Result is one pass. Short means the day already had a full pass; a short
// pass that found nothing to do has no Attempts and wrote nothing. Attempts
// are what this pass tried; Record is the whole day. Paths are the responses
// Run archived, relative to the data folder, for the caller to commit with
// the store's dump. Summary is the store after the pass's last recompute.
type Result struct {
	Record   runs.Record
	Short    bool
	Attempts []runs.Attempt
	Paths    []string
	Summary  store.Summary
}

type target struct {
	db  *sql.DB
	dir string
}

// Run runs one pass against the store in db, archiving each response under
// dataDir/raw/.
func Run(db *sql.DB, dataDir string, collectors []Collector, now func() time.Time) (Result, error) {
	at := target{db: db, dir: dataDir}
	start := now()
	seen := map[string]bool{}
	for _, c := range collectors {
		if seen[c.Source()] {
			return Result{}, fmt.Errorf("two collectors for source %q", c.Source())
		}
		seen[c.Source()] = true
	}
	earlier, done, err := store.RunRecord(db, start)
	if err != nil {
		return Result{}, err
	}
	set, err := store.LoadSet(db)
	if err != nil {
		return Result{}, err
	}
	if done {
		return short(at, collectors, now, earlier, set.Runs)
	}

	rec := runs.Record{Date: runs.Day(start), StartedAt: start}
	var res Result
	for _, c := range collectors {
		tried := now()
		s := collect(at, c, now, rec.Date, runs.LastRead(set.Runs, c.Source()))
		rec.Sources = append(rec.Sources, s)
		res.Attempts = append(res.Attempts, runs.Attempt{At: tried, PassStarted: start, Pass: runs.FullPass, Source: s})
		res.Paths = append(res.Paths, s.Archived...)
	}
	rec.FinishedAt = now()
	rec.Attempts = res.Attempts
	return write(at, rec, res, now())
}

func write(at target, rec runs.Record, res Result, when time.Time) (Result, error) {
	sum, err := store.Write(at.db, store.Change{Run: &rec, Attempts: res.Attempts}, when)
	if err != nil {
		return Result{}, err
	}
	keeps, err := store.KeepsNotes(at.db)
	if err != nil {
		return Result{}, err
	}
	if !keeps {
		rec = withoutNotes(rec)
	}
	res.Record, res.Summary = rec, sum
	return res, nil
}

func withoutNotes(r runs.Record) runs.Record {
	r.Sources = slices.Clone(r.Sources)
	for i := range r.Sources {
		r.Sources[i].Notes = nil
	}
	r.Attempts = slices.Clone(r.Attempts)
	for i := range r.Attempts {
		r.Attempts[i].Notes = nil
	}
	return r
}

func short(at target, collectors []Collector, now func() time.Time, rec runs.Record, records []runs.Record) (Result, error) {
	start := now()
	res := Result{Short: true}
	for _, c := range collectors {
		i := slices.IndexFunc(rec.Sources, func(s runs.Source) bool { return s.Source == c.Source() })
		if i < 0 || rec.Sources[i].Status == runs.Skipped {
			tried := now()
			s := collect(at, c, now, rec.Date, runs.LastRead(records, c.Source()))
			if i < 0 {
				rec.Sources = append(rec.Sources, s)
			} else {
				rec.Sources[i] = s
			}
			res.Attempts = append(res.Attempts, runs.Attempt{At: tried, PassStarted: start, Pass: runs.RetryPass, Source: s})
			res.Paths = append(res.Paths, s.Archived...)
			continue
		}

		set, err := store.LoadSet(at.db)
		if err != nil {
			return Result{}, err
		}
		late := lateReads(DueReads(set, c.Platforms(), start), rec.StartedAt, nextFirstSlot(start))
		if len(late) == 0 {
			continue
		}
		tried := now()
		a := runs.Source{Source: c.Source(), Status: runs.Read, LastReadOn: rec.Date}
		if err := readDue(at, c, now, late, &a); err != nil {
			a.Status, a.Reason, a.LastReadOn = runs.Skipped, reason(err), runs.LastRead(records, c.Source())
		}
		s := &rec.Sources[i]
		s.Due = append(s.Due, a.Due...)
		s.Reads += a.Reads
		s.Archived = append(s.Archived, a.Archived...)
		if a.Status == runs.Skipped {
			s.Status, s.Reason, s.LastReadOn = a.Status, a.Reason, a.LastReadOn
		}
		res.Attempts = append(res.Attempts, runs.Attempt{At: tried, PassStarted: start, Pass: runs.LateReads, Source: a})
		res.Paths = append(res.Paths, a.Archived...)
	}
	res.Record = rec
	if len(res.Attempts) == 0 {
		return res, nil
	}
	rec.ShortPasses = append(rec.ShortPasses, start)
	rec.Attempts = append(rec.Attempts, res.Attempts...)
	return write(at, rec, res, now())
}

func nextFirstSlot(t time.Time) time.Time {
	y, m, d := t.In(content.Pacific).Date()
	return time.Date(y, m, d+1, FirstSlotHour, 0, 0, 0, content.Pacific)
}

func lateReads(due []Due, fullPass, next time.Time) []Due {
	var out []Due
	for _, d := range due {
		origin, _ := d.Post.AgeOrigin()
		if origin.Add(d.CheckIn.Age).After(fullPass) || origin.Add(d.CheckIn.Limit).Before(next) {
			out = append(out, d)
		}
	}
	return out
}

func reason(err error) string {
	var skip *SkipError
	if errors.As(err, &skip) {
		return skip.Reason
	}
	return "failed: " + err.Error()
}

func collect(at target, c Collector, now func() time.Time, day, lastRead string) runs.Source {
	s := runs.Source{Source: c.Source(), Status: runs.Read, LastReadOn: lastRead}
	fail := func(err error) runs.Source {
		s.Status, s.LastReadOn, s.Reason = runs.Skipped, lastRead, reason(err)
		return s
	}

	before, err := store.LoadSet(at.db)
	if err != nil {
		return fail(err)
	}
	list, err := c.List(now())
	if err != nil {
		return fail(err)
	}
	if s.Listed, err = keep(at, c.Source(), list, now(), &s); err != nil {
		return fail(err)
	}
	set, err := store.LoadSet(at.db)
	if err != nil {
		return fail(err)
	}
	known := map[content.PostID]bool{}
	for _, p := range before.Posts {
		known[p.ID] = true
	}
	var matched raw.Parts
	for _, p := range raw.PlaceStrays(set) {
		if !slices.Contains(c.Platforms(), p.Platform) {
			continue
		}
		if p.Matched || !known[p.Stray] {
			s.Notes = append(s.Notes, fmt.Sprintf("%s %s: %s", p.Post, p.URL, p.Note))
		}
		if !p.Matched {
			continue
		}
		l := raw.Link{Piece: p.Piece, Platform: p.Platform, URL: p.URL, Source: raw.PlannedTime, EnteredAt: now()}
		if l.Path, err = raw.WriteLink(at.dir, l); err != nil {
			return fail(err)
		}
		matched.Links = append(matched.Links, l)
		s.Archived = append(s.Archived, l.Path)
	}
	if len(matched.Links) > 0 {
		if _, err := store.Write(at.db, store.Change{Parts: matched}, now()); err != nil {
			return fail(err)
		}
		if set, err = store.LoadSet(at.db); err != nil {
			return fail(err)
		}
	}
	for _, p := range set.Posts {
		if !known[p.ID] {
			s.NewPosts = append(s.NewPosts, string(p.ID))
		}
	}
	if err := readDue(at, c, now, DueReads(set, c.Platforms(), now()), &s); err != nil {
		return fail(err)
	}
	s.LastReadOn = day
	return s
}

func readDue(at target, c Collector, now func() time.Time, due []Due, s *runs.Source) error {
	if len(due) == 0 {
		return nil
	}
	for _, d := range due {
		s.Due = append(s.Due, runs.DueRead{Post: string(d.Post.ID), CheckIn: d.CheckIn.Name})
	}
	read, err := c.Read(now(), due)
	if err != nil {
		return err
	}
	_, err = keep(at, c.Source(), read, now(), s)
	return err
}

func keep(at target, source string, r Response, when time.Time, s *runs.Source) (int, error) {
	if len(r.Body) == 0 {
		return 0, nil
	}
	rel, collected, err := raw.WriteCollected(at.dir, source, r.Name, r.Body, when)
	if err != nil {
		return 0, err
	}
	var parts raw.Parts
	parts.Add(collected, rel)
	if _, err := store.Write(at.db, store.Change{Parts: parts}, when); err != nil {
		src := filepath.Join(at.dir, filepath.FromSlash(rel))
		dst := filepath.Join(at.dir, DamagedDir, filepath.FromSlash(rel))
		if merr := move(src, dst); merr != nil {
			return 0, errors.Join(err, merr)
		}
		return 0, fmt.Errorf("%w; the response is kept in %s/%s", err, DamagedDir, rel)
	}
	s.Reads += len(collected.Reads) + len(collected.Visits)
	s.Archived = append(s.Archived, rel)
	return len(collected.Listed), nil
}

var byHand = map[content.Metric]bool{"explicit_project_question_authors": true}

func DueReads(set raw.Set, platforms []content.Platform, now time.Time) []Due {
	numbers := numbersOf(set.Reads)
	var out []Due
	for _, p := range set.Posts {
		origin, _ := p.AgeOrigin()
		if origin == nil || p.URL == "" || !slices.Contains(platforms, p.Platform) {
			continue
		}
		obs := content.Observe(p, numbers)
		for _, c := range content.CheckIns {
			if !open(*origin, c, now) || served(obs, c) {
				continue
			}
			out = append(out, Due{Post: p, CheckIn: c})
		}
	}
	return out
}

func open(origin time.Time, c content.CheckIn, now time.Time) bool {
	return !now.Before(origin.Add(c.Age)) && !now.After(origin.Add(c.Limit))
}

func served(obs []content.Observation, c content.CheckIn) bool {
	missing := false
	for _, o := range obs {
		if o.CheckIn.Name != c.Name {
			continue
		}
		if o.Status == content.Read && o.Number.Source != content.Manual {
			return true
		}
		if o.Status == content.NotYetRead && !byHand[o.Metric] {
			missing = true
		}
	}
	return !missing
}

func numbersOf(reads []raw.Read) []content.Number {
	var out []content.Number
	for _, r := range reads {
		for m, v := range r.Numbers.All() {
			out = append(out, content.Number{Post: r.Post, Metric: m, Value: v, Kind: r.Kind, Source: r.Source, ReadAt: r.ReadAt, AsOf: r.AsOf, RawPath: r.Path})
		}
	}
	return out
}

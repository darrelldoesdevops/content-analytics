package store

import (
	"bytes"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/atomicfile"
	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
)

// DumpFile is the plain-text dump of the record tables, beside store.sqlite.
const DumpFile = "store.sql"

var (
	recordTables = recordOrder()
	dumpTables   = append([]string{"schema_migrations"}, recordTables...)
	insertOnly   = regexp.MustCompile(`CREATE TRIGGER (\w+)_no_update `)
)

func recordOrder() []string {
	said := map[string]bool{}
	for _, d := range contract {
		if strings.HasPrefix(d.meaning, "The record") {
			said[d.name] = true
		}
	}
	var out []string
	for _, m := range migrations {
		for _, g := range insertOnly.FindAllStringSubmatch(m.sql, -1) {
			if said[g[1]] {
				out = append(out, g[1])
				delete(said, g[1])
			}
		}
	}
	for _, d := range contract {
		if said[d.name] {
			out = append(out, d.name)
		}
	}
	return out
}

type queryer interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

// Change is one write to the record: new facts, and a pass's attempts. Run
// names the day; its daily_passes row is inserted the first time only.
type Change struct {
	Parts    raw.Parts
	Run      *runs.Record
	Attempts []runs.Attempt
}

// Write inserts a Change and recomputes, in one transaction: if the record
// would not put together (for example a read of a Post nothing names), nothing
// is written.
func Write(db *sql.DB, c Change, at time.Time) (Summary, error) {
	tx, err := db.Begin()
	if err != nil {
		return Summary{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := insertParts(tx, c.Parts, at); err != nil {
		return Summary{}, err
	}
	if c.Run != nil {
		attempts := c.Attempts
		if attempts == nil {
			attempts = runs.FromSources(*c.Run)
		}
		if err := putPass(tx, *c.Run, attempts, at); err != nil {
			return Summary{}, err
		}
	}
	set, err := loadSet(tx)
	if err != nil {
		return Summary{}, err
	}
	sum, err := derive(tx, set)
	if err != nil {
		return Summary{}, err
	}
	sum.TakenOver, sum.Shared = registeredLinks(set, c.Parts.Registrations)
	return sum, tx.Commit()
}

func registeredLinks(set raw.Set, registrations [][]raw.PieceLabels) (map[content.PostID]content.PostID, [][2]content.PostID) {
	registered := map[content.PieceID]bool{}
	for _, pieces := range registrations {
		for _, p := range pieces {
			registered[p.Piece] = true
		}
	}
	pieceOf := map[content.PostID]content.PieceID{}
	byLink := map[string][]content.PostID{}
	for _, p := range set.Posts {
		pieceOf[p.ID] = p.Piece
		if p.URL != "" {
			byLink[linkOf(p)] = append(byLink[linkOf(p)], p.ID)
		}
	}
	taken := map[content.PostID]content.PostID{}
	for from, to := range set.TakenOver {
		if registered[pieceOf[to]] {
			taken[from] = to
		}
	}
	var shared [][2]content.PostID
	for _, p := range set.Posts {
		if !registered[p.Piece] {
			continue
		}
		for _, other := range byLink[linkOf(p)] {
			if other != p.ID {
				shared = append(shared, [2]content.PostID{p.ID, other})
			}
		}
	}
	return taken, shared
}

func linkOf(p content.Post) string { return string(p.Platform) + " " + raw.LinkKey(p.URL) }

func recTime(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func recTimeOrNull(t *time.Time) any {
	if t == nil {
		return nil
	}
	return recTime(*t)
}

func insertParts(tx *sql.Tx, p raw.Parts, at time.Time) error {
	now := recTime(at)
	for _, s := range p.Sheets {
		if _, err := tx.Exec(`INSERT INTO sheet_posts (raw_path, sheet_row, post_id, piece_id, batch, piece_name, platform, url, planned_publish_at, published_at, recorded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			s.Path, s.Row, string(s.ID), string(s.Piece), s.Batch, s.PieceName, string(s.Platform), nullable(s.URL), recTimeOrNull(s.Planned), recTimeOrNull(s.Published), now); err != nil {
			return fmt.Errorf("%s row %d: %w", s.Path, s.Row, err)
		}
	}
	for _, l := range p.Listed {
		if _, err := tx.Exec(`INSERT INTO listed_posts (platform, listed_key, url, published_at, raw_path, recorded_at, post_type) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			string(l.Platform), l.Key, l.URL, recTimeOrNull(l.PublishedAt), l.Path, now, nullable(string(l.Type))); err != nil {
			return fmt.Errorf("%s: %w", l.Path, err)
		}
	}
	for _, l := range p.Links {
		if _, err := tx.Exec(`INSERT INTO post_links (post_id, piece_id, platform, url, source, entered_at, raw_path, recorded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			string(l.Post()), string(l.Piece), string(l.Platform), l.URL, string(l.By()), recTime(l.EnteredAt), l.Path, now); err != nil {
			return fmt.Errorf("%s: %w", l.Path, err)
		}
	}
	var moved map[[2]content.PostID]bool
	for _, r := range p.Reads {
		var replaces any
		if r.Replaces != "" {
			if moved == nil {
				var err error
				if moved, err = recordedMoves(tx, p.Registrations); err != nil {
					return err
				}
			}
			id, err := readNamed(tx, r.Replaces, r.Post, moved)
			if err != nil {
				return fmt.Errorf("%s: %w", r.Path, err)
			}
			replaces = id
		}
		var post, link, url any
		if r.Post == "" {
			link = r.URL
		} else {
			post, url = string(r.Post), nullable(r.URL)
		}
		res, err := tx.Exec(`INSERT INTO raw_reads (post_id, link, kind, source, read_at, as_of, entered_at, published_at, url, replaces_id, raw_path, recorded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			post, link, string(r.Kind), string(r.Source), recTime(r.ReadAt), recTime(r.AsOf), recTimeOrNull(r.EnteredAt), recTimeOrNull(r.PublishedAt), url, replaces, r.Path, now)
		if err != nil {
			return fmt.Errorf("%s: %w", r.Path, err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return err
		}
		for m, v := range r.Numbers.All() {
			if _, err := tx.Exec(`INSERT INTO raw_read_numbers (read_id, metric, value) VALUES (?, ?, ?)`, id, string(m), v); err != nil {
				return fmt.Errorf("%s %s: %w", r.Path, m, err)
			}
		}
	}
	for _, pieces := range p.Registrations {
		for _, pl := range pieces {
			args := []any{pl.Path, recTime(pl.RegisteredAt), string(pl.Piece), pl.Batch, pl.Name}
			for _, d := range content.Dimensions {
				args = append(args, nullable(pl.Labels[d]))
			}
			args = append(args, nullable(pl.Tactic), now)
			if _, err := tx.Exec(`INSERT INTO registered_pieces (raw_path, registered_at, piece_id, batch, piece_name, `+dimensionColumns("")+`, tactic, recorded_at) VALUES (?`+strings.Repeat(", ?", len(args)-1)+`)`, args...); err != nil {
				return fmt.Errorf("%s %s: %w", pl.Path, pl.Piece, err)
			}
			for _, platform := range content.Platforms {
				if link, ok := pl.Links[platform]; ok {
					if _, err := tx.Exec(`INSERT INTO registered_links (raw_path, piece_id, platform, url) VALUES (?, ?, ?, ?)`, pl.Path, string(pl.Piece), string(platform), link); err != nil {
						return fmt.Errorf("%s %s: %w", pl.Path, pl.Piece, err)
					}
				}
			}
		}
	}
	if err := insertVisits(tx, p.Visits, now); err != nil {
		return err
	}
	if err := insertReach(tx, p.Reach, now); err != nil {
		return err
	}
	if err := insertRetention(tx, p.Curves, now); err != nil {
		return err
	}
	return insertTotals(tx, p.Totals)
}

// Knows reports whether any record row came from the archived file rel.
func Knows(db *sql.DB, rel string) (bool, error) {
	for _, t := range []string{"raw_reads", "sheet_posts", "registered_pieces", "listed_posts", "account_totals", "checkout_reads", "post_links", "youtube_reach_reports"} {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM `+t+` WHERE raw_path = ?`, rel).Scan(&n); err != nil {
			return false, err
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

func recordedMoves(q queryer, registrations [][]raw.PieceLabels) (map[[2]content.PostID]bool, error) {
	p, err := loadParts(q)
	if err != nil {
		return nil, err
	}
	p.Registrations = append(p.Registrations, registrations...)
	set, err := raw.Assemble(p)
	return set.Moves, err
}

func readNamed(q queryer, path string, post content.PostID, moved map[[2]content.PostID]bool) (int64, error) {
	rows, err := q.Query(`SELECT id, COALESCE(post_id, '') FROM raw_reads WHERE raw_path = ?`, path)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()
	var id int64
	var of string
	n := 0
	for rows.Next() {
		if err := rows.Scan(&id, &of); err != nil {
			return 0, err
		}
		n++
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}
	switch {
	case n == 0:
		return 0, fmt.Errorf("replaces %s, which is not a Raw read", path)
	case n > 1:
		return 0, fmt.Errorf("replaces %s, which holds %d reads; name one by raw_reads.id", path, n)
	case of != string(post) && !moved[[2]content.PostID{content.PostID(of), post}]:
		return 0, fmt.Errorf("replaces %s, a read of another Post that no recorded link moved to %s", path, post)
	}
	return id, nil
}

func insertTotals(tx *sql.Tx, totals []raw.AccountTotal) error {
	for _, a := range totals {
		if _, err := tx.Exec(`INSERT INTO account_totals (platform, metric, value, from_day, through_day, read_at, source, raw_path) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			string(a.Platform), a.Metric, a.Value, day(a.From), day(a.Through), stamp(a.ReadAt), string(a.Source), a.Path); err != nil {
			return fmt.Errorf("%s: %w", a.Path, err)
		}
	}
	return nil
}

func putPass(tx *sql.Tx, r runs.Record, attempts []runs.Attempt, at time.Time) error {
	if err := r.Validate(); err != nil {
		return err
	}
	now := recTime(at)
	notes, err := hasNotes(tx)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO daily_passes (pass_date, started_at, finished_at, recorded_at)
		SELECT ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM daily_passes WHERE pass_date = ?)`,
		r.Date, recTime(r.StartedAt), recTime(r.FinishedAt), now, r.Date); err != nil {
		return err
	}
	for _, a := range attempts {
		newPosts, err := json.Marshal(nonNil(a.NewPosts))
		if err != nil {
			return err
		}
		due, err := json.Marshal(nonNil(a.Due))
		if err != nil {
			return err
		}
		reads, err := json.Marshal(nonNil(a.Archived))
		if err != nil {
			return err
		}
		args := []any{r.Date, recTime(a.PassStarted), recTime(a.At), a.Pass, a.Source.Source, string(a.Status), nullable(a.Reason), nullable(a.LastReadOn), a.Listed, string(newPosts), string(due), a.Reads, string(reads), now}
		cols := "pass_date, pass_started_at, attempted_at, pass, source, status, reason, last_read_on, listed, new_posts, due, reads, archived, recorded_at"
		if notes {
			b, err := json.Marshal(nonNil(a.Notes))
			if err != nil {
				return err
			}
			cols, args = cols+", notes", append(args, string(b))
		}
		if _, err := tx.Exec(`INSERT INTO run_records (`+cols+`) VALUES (?`+strings.Repeat(", ?", len(args)-1)+`)`, args...); err != nil {
			return err
		}
	}
	return nil
}

// KeepsNotes reports whether the store has run_records.notes; a pass's
// notes are printed either way and kept only where it does.
func KeepsNotes(db *sql.DB) (bool, error) { return hasNotes(db) }

func hasNotes(q queryer) (bool, error) {
	var n int
	err := q.QueryRow(`SELECT count(*) FROM pragma_table_info('run_records') WHERE name = 'notes'`).Scan(&n)
	return n > 0, err
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// RunRecord is the run record of the Pacific day of now, if that day had a
// full pass.
func RunRecord(db *sql.DB, now time.Time) (runs.Record, bool, error) {
	recs, err := loadRuns(db, runs.Day(now))
	if err != nil || len(recs) == 0 {
		return runs.Record{}, false, err
	}
	return recs[0], true, nil
}

func loadRuns(q queryer, only ...string) ([]runs.Record, error) {
	where, args := "", []any{}
	if len(only) > 0 {
		where, args = " WHERE pass_date = ?", []any{only[0]}
	}
	rows, err := q.Query(`SELECT pass_date, started_at, finished_at FROM daily_passes`+where+` ORDER BY pass_date`, args...)
	if err != nil {
		return nil, err
	}
	type day struct {
		date              string
		started, finished time.Time
	}
	var days []day
	for rows.Next() {
		var d day
		var started, finished string
		if err := rows.Scan(&d.date, &started, &finished); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if d.started, err = parseRec(started); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if d.finished, err = parseRec(finished); err != nil {
			_ = rows.Close()
			return nil, err
		}
		days = append(days, d)
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var out []runs.Record
	for _, d := range days {
		attempts, err := loadAttempts(q, d.date)
		if err != nil {
			return nil, err
		}
		r := runs.Fold(d.date, d.started, d.finished, attempts)
		r.Path = "run_records/" + d.date
		out = append(out, r)
	}
	return out, nil
}

func loadAttempts(q queryer, date string) ([]runs.Attempt, error) {
	notes, err := hasNotes(q)
	if err != nil {
		return nil, err
	}
	col := `'[]'`
	if notes {
		col = `COALESCE(notes, '[]')`
	}
	rows, err := q.Query(`SELECT pass_started_at, attempted_at, pass, source, status, COALESCE(reason, ''), COALESCE(last_read_on, ''), listed, new_posts, due, reads, archived, `+col+` FROM run_records WHERE pass_date = ? ORDER BY id`, date)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []runs.Attempt
	for rows.Next() {
		var a runs.Attempt
		var started, at, status, newPosts, due, reads, notes string
		if err := rows.Scan(&started, &at, &a.Pass, &a.Source.Source, &status, &a.Reason, &a.LastReadOn, &a.Listed, &newPosts, &due, &a.Reads, &reads, &notes); err != nil {
			return nil, err
		}
		a.Status = runs.Status(status)
		if a.PassStarted, err = parseRec(started); err != nil {
			return nil, err
		}
		if a.At, err = parseRec(at); err != nil {
			return nil, err
		}
		for _, f := range []struct {
			text string
			into any
		}{{newPosts, &a.NewPosts}, {due, &a.Due}, {reads, &a.Archived}, {notes, &a.Notes}} {
			if err := json.Unmarshal([]byte(f.text), f.into); err != nil {
				return nil, fmt.Errorf("run_records %s %s: %w", date, a.Source.Source, err)
			}
		}
		if len(a.NewPosts) == 0 {
			a.NewPosts = nil
		}
		if len(a.Due) == 0 {
			a.Due = nil
		}
		if len(a.Archived) == 0 {
			a.Archived = nil
		}
		if len(a.Notes) == 0 {
			a.Notes = nil
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// LoadSet puts the record together: Posts, reads (replaced ones left out),
// Labels, account totals and run records.
func LoadSet(db *sql.DB) (raw.Set, error) { return loadSet(db) }

// LoadParts is the record as the facts it holds.
func LoadParts(db *sql.DB) (raw.Parts, error) { return loadParts(db) }

func loadSet(q queryer) (raw.Set, error) {
	p, err := loadParts(q)
	if err != nil {
		return raw.Set{}, err
	}
	set, err := raw.Assemble(p)
	if err != nil {
		return raw.Set{}, err
	}
	set.Runs, err = loadRuns(q)
	return set, err
}

func parseRec(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	return t.In(content.Pacific), err
}

func parseRecOrNil(s sql.NullString) (*time.Time, error) {
	if !s.Valid {
		return nil, nil
	}
	t, err := parseRec(s.String)
	return &t, err
}

func loadParts(q queryer) (raw.Parts, error) {
	var p raw.Parts
	if err := loadSheets(q, &p); err != nil {
		return raw.Parts{}, err
	}
	if err := loadReads(q, &p); err != nil {
		return raw.Parts{}, err
	}
	if err := loadRegistrations(q, &p); err != nil {
		return raw.Parts{}, err
	}
	if err := loadListed(q, &p); err != nil {
		return raw.Parts{}, err
	}
	if err := loadVisits(q, &p); err != nil {
		return raw.Parts{}, err
	}
	if err := loadRetention(q, &p); err != nil {
		return raw.Parts{}, err
	}
	if err := loadLinks(q, &p); err != nil {
		return raw.Parts{}, err
	}
	if err := loadReach(q, &p); err != nil {
		return raw.Parts{}, err
	}
	return p, loadTotals(q, &p)
}

func loadLinks(q queryer, p *raw.Parts) error {
	rows, err := q.Query(`SELECT piece_id, platform, url, source, entered_at, raw_path FROM post_links ORDER BY id`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var l raw.Link
		var piece, platform, source, entered string
		if err := rows.Scan(&piece, &platform, &l.URL, &source, &entered, &l.Path); err != nil {
			return err
		}
		l.Piece, l.Platform, l.Source = content.PieceID(piece), content.Platform(platform), raw.LinkSource(source)
		if l.EnteredAt, err = parseRec(entered); err != nil {
			return err
		}
		p.Links = append(p.Links, l)
	}
	return rows.Err()
}

func loadSheets(q queryer, p *raw.Parts) error {
	rows, err := q.Query(`SELECT raw_path, sheet_row, post_id, piece_id, batch, piece_name, platform, COALESCE(url, ''), planned_publish_at, published_at FROM sheet_posts ORDER BY raw_path, sheet_row`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var s raw.SheetPost
		var id, piece, platform string
		var planned, published sql.NullString
		if err := rows.Scan(&s.Path, &s.Row, &id, &piece, &s.Batch, &s.PieceName, &platform, &s.URL, &planned, &published); err != nil {
			return err
		}
		s.ID, s.Piece, s.Platform = content.PostID(id), content.PieceID(piece), content.Platform(platform)
		if s.Planned, err = parseRecOrNil(planned); err != nil {
			return err
		}
		if s.Published, err = parseRecOrNil(published); err != nil {
			return err
		}
		p.Sheets = append(p.Sheets, s)
	}
	return rows.Err()
}

func loadReads(q queryer, p *raw.Parts) error {
	numbers := map[int64]*content.Numbers{}
	nrows, err := q.Query(`SELECT read_id, metric, value FROM raw_read_numbers ORDER BY read_id, metric`)
	if err != nil {
		return err
	}
	for nrows.Next() {
		var id int64
		var m string
		var v float64
		if err := nrows.Scan(&id, &m, &v); err != nil {
			_ = nrows.Close()
			return err
		}
		if numbers[id] == nil {
			numbers[id] = &content.Numbers{}
		}
		numbers[id].Set(content.Metric(m), v)
	}
	if err := nrows.Close(); err != nil {
		return err
	}

	rows, err := q.Query(`
		SELECT id, COALESCE(post_id, ''), COALESCE(link, ''), kind, source, read_at, as_of, entered_at, published_at, COALESCE(url, ''), raw_path
		FROM raw_reads
		WHERE id NOT IN (SELECT replaces_id FROM raw_reads WHERE replaces_id IS NOT NULL)
		ORDER BY id`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var post, link, kind, source, readAt, asOf, url string
		var entered, published sql.NullString
		var r raw.Read
		if err := rows.Scan(&id, &post, &link, &kind, &source, &readAt, &asOf, &entered, &published, &url, &r.Path); err != nil {
			return err
		}
		r.Post, r.Kind, r.Source, r.URL = content.PostID(post), content.Kind(kind), content.Source(source), url
		if post == "" {
			r.URL = link
		}
		if r.ReadAt, err = parseRec(readAt); err != nil {
			return err
		}
		if r.AsOf, err = parseRec(asOf); err != nil {
			return err
		}
		if r.EnteredAt, err = parseRecOrNil(entered); err != nil {
			return err
		}
		if r.PublishedAt, err = parseRecOrNil(published); err != nil {
			return err
		}
		if n := numbers[id]; n != nil {
			r.Numbers = *n
		}
		if r.Numbers.Len() == 0 {
			return fmt.Errorf("raw_reads %d (%s) has no numbers", id, r.Path)
		}
		p.Reads = append(p.Reads, r)
	}
	return rows.Err()
}

func loadRegistrations(q queryer, p *raw.Parts) error {
	links := map[[2]string]map[content.Platform]string{}
	lrows, err := q.Query(`SELECT raw_path, piece_id, platform, url FROM registered_links`)
	if err != nil {
		return err
	}
	for lrows.Next() {
		var path, piece, platform, url string
		if err := lrows.Scan(&path, &piece, &platform, &url); err != nil {
			_ = lrows.Close()
			return err
		}
		k := [2]string{path, piece}
		if links[k] == nil {
			links[k] = map[content.Platform]string{}
		}
		links[k][content.Platform(platform)] = url
	}
	if err := lrows.Close(); err != nil {
		return err
	}

	rows, err := q.Query(`SELECT raw_path, registered_at, piece_id, batch, piece_name, ` + dimensionColumns("") + `, tactic FROM registered_pieces ORDER BY raw_path, rowid`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	last := ""
	for rows.Next() {
		var pl raw.PieceLabels
		var registered, piece string
		labels := make([]sql.NullString, len(content.Dimensions))
		dest := []any{&pl.Path, &registered, &piece, &pl.Batch, &pl.Name}
		for i := range labels {
			dest = append(dest, &labels[i])
		}
		var tactic sql.NullString
		dest = append(dest, &tactic)
		if err := rows.Scan(dest...); err != nil {
			return err
		}
		pl.Piece, pl.Tactic = content.PieceID(piece), tactic.String
		if pl.RegisteredAt, err = parseRec(registered); err != nil {
			return err
		}
		pl.Labels = map[content.Dimension]string{}
		for i, d := range content.Dimensions {
			if labels[i].Valid {
				pl.Labels[d] = labels[i].String
			}
		}
		pl.Links = links[[2]string{pl.Path, piece}]
		if pl.Links == nil {
			pl.Links = map[content.Platform]string{}
		}
		if pl.Path != last {
			p.Registrations = append(p.Registrations, nil)
			last = pl.Path
		}
		p.Registrations[len(p.Registrations)-1] = append(p.Registrations[len(p.Registrations)-1], pl)
	}
	return rows.Err()
}

func loadListed(q queryer, p *raw.Parts) error {
	rows, err := q.Query(`SELECT platform, listed_key, url, published_at, raw_path, COALESCE(post_type, '') FROM listed_posts ORDER BY id`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var l raw.Listed
		var platform, typ string
		var published sql.NullString
		if err := rows.Scan(&platform, &l.Key, &l.URL, &published, &l.Path, &typ); err != nil {
			return err
		}
		l.Platform, l.Type = content.Platform(platform), content.PostType(typ)
		if l.PublishedAt, err = parseRecOrNil(published); err != nil {
			return err
		}
		p.Listed = append(p.Listed, l)
	}
	return rows.Err()
}

func loadTotals(q queryer, p *raw.Parts) error {
	rows, err := q.Query(`SELECT platform, metric, value, from_day, through_day, read_at, source, raw_path FROM account_totals ORDER BY rowid`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var a raw.AccountTotal
		var platform, from, through, readAt, source string
		if err := rows.Scan(&platform, &a.Metric, &a.Value, &from, &through, &readAt, &source, &a.Path); err != nil {
			return err
		}
		a.Platform, a.Source = content.Platform(platform), content.Source(source)
		if a.From, err = time.ParseInLocation(time.DateOnly, from, content.Pacific); err != nil {
			return err
		}
		if a.Through, err = time.ParseInLocation(time.DateOnly, through, content.Pacific); err != nil {
			return err
		}
		if a.ReadAt, err = time.Parse(time.RFC3339, readAt); err != nil {
			return err
		}
		p.Totals = append(p.Totals, a)
	}
	return rows.Err()
}

// Dump is the store as plain SQL: the migration number, every table and
// trigger, and the rows of the record tables in a fixed order. Worked-out
// tables are left empty: ca restore recomputes them.
func Dump(db *sql.DB) ([]byte, error) {
	var b bytes.Buffer
	var v int
	if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
		return nil, err
	}
	fmt.Fprintf(&b, "PRAGMA user_version = %d;\nBEGIN TRANSACTION;\n", v)
	rows, err := db.Query(`SELECT type, sql FROM sqlite_master WHERE sql IS NOT NULL AND name NOT LIKE 'sqlite_%'
		ORDER BY CASE type WHEN 'table' THEN 0 WHEN 'index' THEN 1 ELSE 2 END, name`)
	if err != nil {
		return nil, err
	}
	var later []string
	for rows.Next() {
		var typ, stmt string
		if err := rows.Scan(&typ, &stmt); err != nil {
			_ = rows.Close()
			return nil, err
		}
		if typ == "table" {
			b.WriteString(stmt + ";\n")
		} else {
			later = append(later, stmt+";\n")
		}
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	for _, t := range dumpTables {
		if err := dumpRows(db, &b, t); err != nil {
			return nil, err
		}
	}
	for _, s := range later {
		b.WriteString(s)
	}
	b.WriteString("COMMIT;\n")
	return b.Bytes(), nil
}

func dumpRows(db *sql.DB, b *bytes.Buffer, table string) error {
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info(?)`, table).Scan(&n); err != nil {
		return err
	}
	order := make([]string, n)
	for i := range order {
		order[i] = strconv.Itoa(i + 1)
	}
	rows, err := db.Query(`SELECT * FROM ` + table + ` ORDER BY ` + strings.Join(order, ", "))
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	vals := make([]any, n)
	ptrs := make([]any, n)
	for i := range vals {
		ptrs[i] = &vals[i]
	}
	for rows.Next() {
		if err := rows.Scan(ptrs...); err != nil {
			return err
		}
		lits := make([]string, n)
		for i, v := range vals {
			lit, err := literal(v)
			if err != nil {
				return fmt.Errorf("%s: %w", table, err)
			}
			lits[i] = lit
		}
		fmt.Fprintf(b, "INSERT INTO %s VALUES(%s);\n", table, strings.Join(lits, ","))
	}
	return rows.Err()
}

func literal(v any) (string, error) {
	switch v := v.(type) {
	case nil:
		return "NULL", nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case float64:
		s := strconv.FormatFloat(v, 'g', -1, 64)
		if !strings.ContainsAny(s, ".eEn") {
			s += ".0"
		}
		return s, nil
	case string:
		return "'" + strings.ReplaceAll(v, "'", "''") + "'", nil
	case []byte:
		return "X'" + hex.EncodeToString(v) + "'", nil
	case bool:
		if v {
			return "1", nil
		}
		return "0", nil
	}
	return "", fmt.Errorf("cannot dump a %T", v)
}

// ErrShrink is a dump with fewer rows in a record table than the committed
// store.sql. Record tables only grow, so the store has lost rows.
var ErrShrink = errors.New("this store has fewer record rows than store.sql")

// WriteDump writes data/store.sql from db, whole or not at all. Unless
// shrink is set, it refuses a dump with fewer rows in any record table than
// the store.sql already there.
func WriteDump(db *sql.DB, dataDir string, shrink bool) (string, error) {
	b, err := Dump(db)
	if err != nil {
		return "", err
	}
	path := filepath.Join(dataDir, DumpFile)
	if old, err := os.ReadFile(path); err == nil && !shrink {
		was, now := insertCounts(old), insertCounts(b)
		for _, t := range dumpTables {
			if now[t] < was[t] {
				return "", fmt.Errorf("%w: %s has %d rows, %s has %d; run ca restore, or pass --force to keep the smaller store", ErrShrink, t, now[t], DumpFile, was[t])
			}
		}
	}
	return DumpFile, atomicfile.Replace(path, b)
}

func insertCounts(dump []byte) map[string]int {
	counts := map[string]int{}
	for _, line := range bytes.Split(dump, []byte("\n")) {
		if rest, ok := bytes.CutPrefix(line, []byte("INSERT INTO ")); ok {
			if name, _, ok := bytes.Cut(rest, []byte(" VALUES(")); ok {
				counts[string(name)]++
			}
		}
	}
	return counts
}

// Restore makes store.sqlite from data/store.sql, applies any newer
// migrations and recomputes.
func Restore(dataDir string) (Summary, error) {
	b, err := os.ReadFile(filepath.Join(dataDir, DumpFile))
	if err != nil {
		return Summary{}, err
	}
	tmp := filepath.Join(dataDir, File+".tmp")
	_ = os.Remove(tmp)
	_ = os.Remove(tmp + "-journal")
	db, err := openRW(tmp)
	if err != nil {
		return Summary{}, err
	}
	sum, err := func() (Summary, error) {
		if _, err := db.Exec(string(b)); err != nil {
			return Summary{}, fmt.Errorf("%s: %w", DumpFile, err)
		}
		if err := migrate(db); err != nil {
			return Summary{}, err
		}
		return Recompute(db)
	}()
	if cerr := db.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return Summary{}, err
	}
	return sum, swapIn(dataDir, tmp)
}

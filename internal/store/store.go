// Package store keeps data/store.sqlite, the record. Raw reads, Posts,
// registrations, listings, account totals, run records, Calls and checkout
// reads are record tables; reads and the other insert-only tables refuse
// UPDATE and DELETE. Every other table (pieces, posts, numbers, observations,
// multiples, piece_labels, daily_pass_sources, checkout_visits and the
// catalog) is worked out from the
// record by Recompute and never edited by hand.
//
// After each write the record tables are dumped to data/store.sql, which the
// data repo keeps in git; Restore makes store.sqlite from it. Rebuild imports
// the response archive under data/raw/ into a new store instead: the one-time
// import, and the second recovery path.
//
// The content creation repo reads the file directly. The contract_tables and
// contract_columns tables describe every table and column it may rely on.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"

	_ "modernc.org/sqlite"
)

const File = "store.sqlite"

// ContractVersion is the store's PRAGMA user_version. It goes up when a
// contract table or column is renamed or removed, never when one is added.
// The migrations a store has had are in schema_migrations.
const ContractVersion = 1

var migrations = []string{schema, checkoutSchema, postTypes, baselineTypes, postLinks}

const busy = "_pragma=busy_timeout(5000)"

type Summary struct {
	Posts    int
	Numbers  int
	Observed int
}

// ErrFileBuilt is a store.sqlite made before the store was the record.
var ErrFileBuilt = errors.New("store.sqlite was built from data/raw/ before the store became the record; run ca rebuild once to import data/raw/ into it")

// ErrMissing is a data folder whose store.sql holds the record while
// store.sqlite is gone: writing would start an empty store and dump it over
// the committed one.
var ErrMissing = errors.New("store.sqlite is missing but store.sql holds the record; run ca restore first")

func Rebuild(dataDir string) (Summary, error) {
	parts, err := raw.LoadParts(dataDir)
	if err != nil {
		return Summary{}, err
	}
	return replace(dataDir, func(db *sql.DB) (Summary, error) {
		return Write(db, Change{Parts: parts}, time.Now())
	})
}

// HoldsRecord reports whether data/store.sqlite already holds record rows,
// which a Rebuild from the archive would replace.
func HoldsRecord(dataDir string) (bool, error) {
	path := filepath.Join(dataDir, File)
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&"+busy)
	if err != nil {
		return false, err
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'raw_reads'`).Scan(&n); err != nil || n == 0 {
		return false, err
	}
	for _, t := range recordTables {
		if err := db.QueryRow(`SELECT count(*) FROM ` + t).Scan(&n); err != nil {
			return false, err
		}
		if n > 0 {
			return true, nil
		}
	}
	return false, nil
}

func replace(dataDir string, fill func(*sql.DB) (Summary, error)) (Summary, error) {
	tmp := filepath.Join(dataDir, File+".tmp")
	_ = os.Remove(tmp)
	_ = os.Remove(tmp + "-journal")
	db, err := openRW(tmp)
	if err != nil {
		return Summary{}, err
	}
	sum, err := func() (Summary, error) {
		if err := migrate(db); err != nil {
			return Summary{}, err
		}
		return fill(db)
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

func swapIn(dataDir, tmp string) error {
	final := filepath.Join(dataDir, File)
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		_ = os.Remove(tmp + suffix)
		if err := os.Remove(final + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.Rename(tmp, final)
}

func openRW(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)&"+busy)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	return db, nil
}

func Open(dataDir string) (*sql.DB, error) {
	path := filepath.Join(dataDir, File)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("%s: %w (run ca restore to make it from store.sql, or ca rebuild to import data/raw/ once)", path, err)
	}
	return sql.Open("sqlite", "file:"+path+"?mode=ro&"+busy)
}

// OpenRecord opens data/store.sqlite for writing, making it and applying any
// migrations it lacks.
func OpenRecord(dataDir string) (*sql.DB, error) {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return nil, err
	}
	if _, err := os.Stat(filepath.Join(dataDir, File)); errors.Is(err, os.ErrNotExist) {
		if _, err := os.Stat(filepath.Join(dataDir, DumpFile)); err == nil {
			return nil, ErrMissing
		}
	}
	db, err := openRW(filepath.Join(dataDir, File))
	if err != nil {
		return nil, err
	}
	if err := migrate(db); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

func migrate(db *sql.DB) error {
	var tracked, files int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&tracked); err != nil {
		return err
	}
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'posts'`).Scan(&files); err != nil {
		return err
	}
	applied := 0
	switch {
	case tracked == 0 && files > 0:
		return ErrFileBuilt
	case tracked > 0:
		if err := db.QueryRow(`SELECT COALESCE(max(version), 0) FROM schema_migrations`).Scan(&applied); err != nil {
			return err
		}
	}
	if applied > len(migrations) {
		return fmt.Errorf("store.sqlite has had %d migrations but this ca knows only %d; update ca", applied, len(migrations))
	}
	for i := applied; i < len(migrations); i++ {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(migrations[i]); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("migration %d: %w", i+1, err)
		}
		if _, err := tx.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, i+1, recTime(time.Now())); err != nil {
			_ = tx.Rollback()
			return err
		}
		if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", ContractVersion)); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Build makes a store in db from a Set already put together, keeping its
// account totals and run records as record rows. Tests use it.
func Build(db *sql.DB, set raw.Set) (Summary, error) {
	if err := migrate(db); err != nil {
		return Summary{}, err
	}
	tx, err := db.Begin()
	if err != nil {
		return Summary{}, err
	}
	defer func() { _ = tx.Rollback() }()
	at := time.Now()
	if err := insertTotals(tx, set.Totals); err != nil {
		return Summary{}, err
	}
	if err := insertVisits(tx, set.Visits, recTime(at)); err != nil {
		return Summary{}, err
	}
	for _, r := range set.Runs {
		if err := putPass(tx, r, runs.FromSources(r), at); err != nil {
			return Summary{}, err
		}
	}
	sum, err := derive(tx, set)
	if err != nil {
		return Summary{}, err
	}
	return sum, tx.Commit()
}

// Recompute works out every table that is not the record from the record.
func Recompute(db *sql.DB) (Summary, error) {
	tx, err := db.Begin()
	if err != nil {
		return Summary{}, err
	}
	defer func() { _ = tx.Rollback() }()
	set, err := loadSet(tx)
	if err != nil {
		return Summary{}, err
	}
	sum, err := derive(tx, set)
	if err != nil {
		return Summary{}, err
	}
	return sum, tx.Commit()
}

var derived = []string{
	"multiples", "observations", "numbers", "piece_labels", "posts", "pieces", "daily_pass_sources", "checkout_visits",
	"platform_metrics", "per_view_metrics", "metrics", "check_ins", "benchmarks", "contract_columns", "contract_tables",
}

func derive(tx *sql.Tx, set raw.Set) (Summary, error) {
	for _, t := range derived {
		if _, err := tx.Exec(`DELETE FROM ` + t); err != nil {
			return Summary{}, err
		}
	}
	if err := loadCatalog(tx); err != nil {
		return Summary{}, err
	}

	posts := map[content.PostID]content.Post{}
	pieces := map[content.PieceID]bool{}
	for _, p := range set.Posts {
		posts[p.ID] = p
		if !pieces[p.Piece] {
			pieces[p.Piece] = true
			if _, err := tx.Exec(`INSERT INTO pieces (id, batch, name) VALUES (?, ?, ?)`,
				string(p.Piece), nullable(p.Batch), p.PieceName); err != nil {
				return Summary{}, err
			}
		}
		_, basis := p.AgeOrigin()
		if _, err := tx.Exec(`INSERT INTO posts (id, piece_id, platform, url, planned_publish_at, published_at, age_from, post_type) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			string(p.ID), string(p.Piece), string(p.Platform), nullable(p.URL), timeOrNull(p.Planned), timeOrNull(p.Published), string(basis), nullable(string(p.Type))); err != nil {
			return Summary{}, err
		}
	}
	if err := loadLabels(tx, set.Labels, pieces); err != nil {
		return Summary{}, err
	}

	numbers, err := collectNumbers(set.Reads, posts)
	if err != nil {
		return Summary{}, err
	}
	for _, n := range numbers {
		if _, err := tx.Exec(`INSERT INTO numbers (post_id, metric, value, kind, source, read_at, as_of, age_hours, raw_path) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			string(n.Post), string(n.Metric), n.Value, string(n.Kind), string(n.Source), stamp(n.ReadAt), stamp(n.AsOf), ageOrNull(posts[n.Post], n.AsOf), n.RawPath); err != nil {
			return Summary{}, err
		}
	}

	if err := loadPass(tx, set); err != nil {
		return Summary{}, err
	}
	if err := insertCheckoutVisits(tx, set); err != nil {
		return Summary{}, err
	}

	sum := Summary{Posts: len(set.Posts), Numbers: len(numbers)}
	var observed []content.Observation
	for _, p := range set.Posts {
		for _, o := range content.Observe(p, numbers) {
			observed = append(observed, o)
			args := []any{string(o.Post), o.CheckIn.Name, string(o.Metric), timeOrNull(o.Due), string(o.Status), nil, nil, nil, nil, nil, nil, nil}
			if n := o.Number; n != nil {
				sum.Observed++
				args[5], args[6], args[7], args[8], args[9], args[10], args[11] = n.Value, stamp(n.ReadAt), stamp(n.AsOf), ageOrNull(p, n.AsOf), string(n.Kind), string(n.Source), n.RawPath
			}
			if _, err := tx.Exec(`INSERT INTO observations (post_id, check_in, metric, due_at, status, value, read_at, as_of, age_hours, kind, source, raw_path) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, args...); err != nil {
				return Summary{}, err
			}
		}
	}
	if err := insertMultiples(tx, content.Judge(set.Posts, observed)); err != nil {
		return Summary{}, err
	}
	return sum, nil
}

func insertMultiples(tx *sql.Tx, judged []content.Judged) error {
	for _, j := range judged {
		status := "no_baseline_yet"
		var baseline, multiple any
		if j.Baseline != nil {
			baseline = *j.Baseline
		}
		if j.Multiple != nil {
			status, multiple = "multiple", *j.Multiple
		}
		if _, err := tx.Exec(`INSERT INTO multiples (post_id, check_in, metric, value, baseline, baseline_posts, multiple, status, baseline_type) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			string(j.Post), j.CheckIn, string(j.Metric), j.Value, baseline, j.BaselinePosts, multiple, status, nullable(string(j.Type))); err != nil {
			return err
		}
	}
	return nil
}

type numberKey struct {
	post   content.PostID
	metric content.Metric
	asOf   int64
	kind   content.Kind
	source content.Source
}

func collectNumbers(reads []raw.Read, posts map[content.PostID]content.Post) ([]content.Number, error) {
	index := map[numberKey]int{}
	var out []content.Number
	for _, r := range reads {
		if _, ok := posts[r.Post]; !ok {
			return nil, fmt.Errorf("%s: no Post %s in any batch sheet", r.Path, r.Post)
		}
		for m, v := range r.Numbers.All() {
			n := content.Number{Post: r.Post, Metric: m, Value: v, Kind: r.Kind, Source: r.Source, ReadAt: r.ReadAt, AsOf: r.AsOf, RawPath: r.Path}
			k := numberKey{r.Post, m, r.AsOf.UnixNano(), r.Kind, r.Source}
			if i, ok := index[k]; ok {
				out[i] = n
				continue
			}
			index[k] = len(out)
			out = append(out, n)
		}
	}
	return out, nil
}

func loadCatalog(tx *sql.Tx) error {
	for _, t := range contract {
		if _, err := tx.Exec(`INSERT INTO contract_tables (table_name, meaning) VALUES (?, ?)`, t.name, t.meaning); err != nil {
			return err
		}
		for _, c := range t.columns {
			if _, err := tx.Exec(`INSERT INTO contract_columns (table_name, column_name, meaning, unit) VALUES (?, ?, ?, ?)`, t.name, c.name, c.meaning, nullable(c.unit)); err != nil {
				return err
			}
		}
	}
	for _, m := range content.Metrics() {
		if _, err := tx.Exec(`INSERT INTO metrics (name, unit, meaning) VALUES (?, ?, ?)`, string(m.Name), m.Unit, m.Meaning); err != nil {
			return err
		}
		for _, p := range m.On {
			if _, err := tx.Exec(`INSERT INTO platform_metrics (platform, metric) VALUES (?, ?)`, string(p), string(m.Name)); err != nil {
				return err
			}
		}
	}
	for _, c := range content.CheckIns {
		scope := "all"
		if c.ViewsOnly {
			scope = "views"
		}
		if _, err := tx.Exec(`INSERT INTO check_ins (name, age_hours, limit_hours, metrics) VALUES (?, ?, ?, ?)`, c.Name, c.Age.Hours(), c.Limit.Hours(), scope); err != nil {
			return err
		}
	}
	for _, pv := range content.PerViews() {
		if _, err := tx.Exec(`INSERT INTO per_view_metrics (name, numerator, unit, meaning) VALUES (?, ?, 'percent', ?)`, string(pv.Name), string(pv.Of), pv.Meaning); err != nil {
			return err
		}
	}
	for _, b := range content.Benchmarks() {
		var high any
		if b.High != nil {
			high = *b.High
		}
		if _, err := tx.Exec(`INSERT INTO benchmarks (name, metric, applies_to, relation, low, high, unit, as_written, source, reference) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			b.Name, nullable(string(b.Metric)), nullable(b.AppliesTo), b.Relation, b.Low, high, b.Unit, b.AsWritten, b.Source, nullable(b.Reference)); err != nil {
			return err
		}
	}
	return nil
}

func loadPass(tx *sql.Tx, set raw.Set) error {
	for _, r := range set.Runs {
		for _, s := range r.Sources {
			var days any
			if n, ok := s.DaysUnread(r.Date); ok {
				days = n
			}
			if _, err := tx.Exec(`INSERT INTO daily_pass_sources (pass_date, source, status, reason, last_read_on, days_unread, listed, due_reads, raw_reads, archived_responses, run_path) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				r.Date, s.Source, string(s.Status), nullable(s.Reason), nullable(s.LastReadOn), days, s.Listed, len(s.Due), s.Reads, len(s.Archived), "run_records/"+r.Date); err != nil {
				return fmt.Errorf("%s: %w", r.Path, err)
			}
		}
	}
	return nil
}

func day(t time.Time) string { return t.In(content.Pacific).Format(time.DateOnly) }

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func timeOrNull(t *time.Time) any {
	if t == nil {
		return nil
	}
	return stamp(*t)
}

func nullable(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func ageOrNull(p content.Post, at time.Time) any {
	origin, _ := p.AgeOrigin()
	if origin == nil {
		return nil
	}
	return math.Round(at.Sub(*origin).Hours()*100) / 100
}

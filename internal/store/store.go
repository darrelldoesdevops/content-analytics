// Package store builds data/store.sqlite from Raw reads. The store is a
// working copy: Rebuild deletes it and derives everything again, so a wrong
// number is fixed in the Raw reads, never in the store.
//
// The content creation repo reads the file directly. The contract_tables and
// contract_columns tables describe every table and column it may rely on.
package store

import (
	"database/sql"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"

	_ "modernc.org/sqlite"
)

const File = "store.sqlite"

// ContractVersion is the store's PRAGMA user_version. It goes up when a
// contract table or column is renamed or removed, never when one is added.
const ContractVersion = 1

type Summary struct {
	Posts    int
	Numbers  int
	Observed int
}

// Rebuild loads every Raw read under dataDir and replaces dataDir/store.sqlite.
// The old store stays in place if anything fails.
func Rebuild(dataDir string) (Summary, error) {
	set, err := raw.Load(dataDir)
	if err != nil {
		return Summary{}, err
	}
	tmp := filepath.Join(dataDir, File+".tmp")
	_ = os.Remove(tmp)
	_ = os.Remove(tmp + "-journal")
	db, err := sql.Open("sqlite", "file:"+tmp+"?_pragma=foreign_keys(1)")
	if err != nil {
		return Summary{}, err
	}
	sum, err := Build(db, set)
	if cerr := db.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(tmp)
		return Summary{}, err
	}
	return sum, os.Rename(tmp, filepath.Join(dataDir, File))
}

// Open opens dataDir/store.sqlite read-only.
func Open(dataDir string) (*sql.DB, error) {
	path := filepath.Join(dataDir, File)
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("%s: %w (run ca rebuild)", path, err)
	}
	return sql.Open("sqlite", "file:"+path+"?mode=ro")
}

// Build creates the schema in an empty database and loads set into it.
func Build(db *sql.DB, set raw.Set) (Summary, error) {
	tx, err := db.Begin()
	if err != nil {
		return Summary{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(schema); err != nil {
		return Summary{}, err
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", ContractVersion)); err != nil {
		return Summary{}, err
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
		if _, err := tx.Exec(`INSERT INTO posts (id, piece_id, platform, url, planned_publish_at, published_at, age_from) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			string(p.ID), string(p.Piece), string(p.Platform), nullable(p.URL), timeOrNull(p.Planned), timeOrNull(p.Published), string(basis)); err != nil {
			return Summary{}, err
		}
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

	sum := Summary{Posts: len(set.Posts), Numbers: len(numbers)}
	for _, p := range set.Posts {
		for _, o := range content.Observe(p, numbers) {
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
	return sum, tx.Commit()
}

type numberKey struct {
	post   content.PostID
	metric content.Metric
	asOf   int64
	kind   content.Kind
	source content.Source
}

// collectNumbers flattens Reads into Numbers. When two Raw reads give the same
// Post, metric, moment, kind and source, the later Raw read wins.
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
	return nil
}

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

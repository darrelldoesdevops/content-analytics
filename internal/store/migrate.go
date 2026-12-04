package store

import (
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

var numbered = map[string]int{
	"20261201T2149-record.sql":          1,
	"20261201T2317-checkout-visits.sql": 2,
	"20261201T2357-post-types.sql":      3,
	"20261202T0148-baseline-types.sql":  4,
	"20261202T0153-post-links.sql":      5,
}

type migration struct {
	name    string
	version int
	sql     string
}

var migrations = mustLoad()

var migrationName = regexp.MustCompile(`^(\d{8}T\d{4})-[a-z0-9]+(-[a-z0-9]+)*\.sql$`)

func mustLoad() []migration {
	files, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		panic(err)
	}
	slices.Sort(files)
	list := make([]migration, 0, len(files))
	for _, f := range files {
		b, err := migrationFiles.ReadFile(f)
		if err != nil {
			panic(err)
		}
		m, err := loaded(f, b)
		if err != nil {
			panic(err)
		}
		list = append(list, m)
	}
	return list
}

func loaded(file string, sql []byte) (migration, error) {
	name := path.Base(file)
	if v, ok := numbered[name]; ok {
		return migration{name, v, string(sql)}, nil
	}
	at := migrationName.FindStringSubmatch(name)
	if at == nil {
		return migration{}, fmt.Errorf("migration %s is not named YYYYMMDDTHHMM-what.sql", name)
	}
	if _, err := time.Parse("20060102T1504", at[1]); err != nil {
		return migration{}, fmt.Errorf("migration %s: %w", name, err)
	}
	v, err := strconv.Atoi(strings.Replace(at[1], "T", "", 1))
	if err != nil {
		return migration{}, err
	}
	return migration{name, v, string(sql)}, nil
}

func migrate(db *sql.DB) error { return apply(db, migrations) }

func apply(db *sql.DB, list []migration) error {
	var tracked, files int
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'schema_migrations'`).Scan(&tracked); err != nil {
		return err
	}
	if err := db.QueryRow(`SELECT count(*) FROM sqlite_master WHERE type = 'table' AND name = 'posts'`).Scan(&files); err != nil {
		return err
	}
	if tracked == 0 && files > 0 {
		return ErrFileBuilt
	}
	done := map[int]bool{}
	if tracked > 0 {
		var err error
		if done, err = appliedVersions(db); err != nil {
			return err
		}
	}
	if err := knowsAll(done, list); err != nil {
		return err
	}
	for _, m := range list {
		if done[m.version] {
			continue
		}
		if err := applyOne(db, m); err != nil {
			return err
		}
	}
	return nil
}

func knowsAll(done map[int]bool, list []migration) error {
	known := map[int]bool{}
	for _, m := range list {
		known[m.version] = true
	}
	for v := range done {
		if !known[v] {
			return fmt.Errorf("store.sqlite has had migration %d, which this ca does not know; update ca", v)
		}
	}
	return nil
}

// NeedsMigration reports whether the store in db lacks a migration this ca
// has, so that only OpenRecord, under the write lock, may open it. A store
// with a migration this ca does not know is an error.
func NeedsMigration(db *sql.DB) (bool, error) {
	var tracked, files int
	if err := db.QueryRow(`SELECT count(*) FILTER (WHERE name = 'schema_migrations'), count(*) FILTER (WHERE name = 'posts') FROM sqlite_master WHERE type = 'table'`).Scan(&tracked, &files); err != nil {
		return false, err
	}
	if tracked == 0 && files > 0 {
		return false, ErrFileBuilt
	}
	if tracked == 0 {
		return false, ErrUntracked
	}
	done, err := appliedVersions(db)
	if err != nil {
		return false, err
	}
	if err := knowsAll(done, migrations); err != nil {
		return false, err
	}
	return slices.ContainsFunc(migrations, func(m migration) bool { return !done[m.version] }), nil
}

func appliedVersions(db *sql.DB) (map[int]bool, error) {
	rows, err := db.Query(`SELECT version FROM schema_migrations`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	done := map[int]bool{}
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		done[v] = true
	}
	return done, rows.Err()
}

func applyOne(db *sql.DB, m migration) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(m.sql); err != nil {
		return fmt.Errorf("migration %s: %w", m.name, err)
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`, m.version, recTime(time.Now())); err != nil {
		return err
	}
	if _, err := tx.Exec(fmt.Sprintf("PRAGMA user_version = %d", ContractVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

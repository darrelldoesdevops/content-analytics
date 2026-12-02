package store

import (
	"database/sql"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestOneFilePerMigration(t *testing.T) {
	files, err := fs.Glob(migrationFiles, "migrations/*")
	if err != nil {
		t.Fatal(err)
	}
	named := regexp.MustCompile(`^migrations/\d{8}T\d{4}-[a-z0-9]+(-[a-z0-9]+)*\.sql$`)
	for _, f := range files {
		if !named.MatchString(f) {
			t.Errorf("%s: name each migration file YYYYMMDDTHHMM-what.sql by the UTC time it was written, not by a number", f)
		}
	}
	frozen := map[string]int{
		"20261201T2149-record.sql":          1,
		"20261201T2317-checkout-visits.sql": 2,
		"20261201T2357-post-types.sql":      3,
		"20261202T0148-baseline-types.sql":  4,
		"20261202T0153-post-links.sql":      5,
	}
	for name, v := range numbered {
		if frozen[name] != v {
			t.Errorf("numbered has %s as %d: only the five migrations made before one file per migration keep a number; add a file to internal/store/migrations instead", name, v)
		}
	}
	if len(numbered) != len(frozen) {
		t.Errorf("numbered has %d entries, want the frozen %d", len(numbered), len(frozen))
	}
	seen := map[int]string{}
	for i, m := range migrations {
		if i < len(frozen) && m.version != i+1 {
			t.Errorf("%s is migration %d, want %d: the numbered ones come first, in order", m.name, m.version, i+1)
		}
		if i >= len(frozen) && m.version <= len(frozen) {
			t.Errorf("%s sorts before a numbered migration", m.name)
		}
		if other, ok := seen[m.version]; ok {
			t.Errorf("%s and %s share version %d; give one a later minute", other, m.name, m.version)
		}
		seen[m.version] = m.name
	}
	if len(migrations) != len(files) {
		t.Errorf("%d migrations loaded from %d files", len(migrations), len(files))
	}
}

func wantEveryMigration(t *testing.T, db *sql.DB) {
	t.Helper()
	var want []int
	for _, m := range migrations {
		want = append(want, m.version)
	}
	rows, err := db.Query(`SELECT version FROM schema_migrations ORDER BY version`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var got []int
	for rows.Next() {
		var v int
		if err := rows.Scan(&v); err != nil {
			t.Fatal(err)
		}
		got = append(got, v)
	}
	if !slices.Equal(got, want) {
		t.Fatalf("schema_migrations has %v, want %v", got, want)
	}
}

func TestEveryMigrationWithALaterFile(t *testing.T) {
	later, err := loaded("migrations/20261203T0905-made-up.sql", []byte(`CREATE TABLE made_up (id INTEGER PRIMARY KEY);`))
	if err != nil {
		t.Fatal(err)
	}
	was := migrations
	migrations = append(slices.Clone(was), later)
	t.Cleanup(func() { migrations = was })
	data := t.TempDir()
	for range 2 {
		db, err := OpenRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		wantEveryMigration(t, db)
		_ = db.Close()
	}
}

func TestMigrationsByName(t *testing.T) {
	numberedStore := func(t *testing.T, upTo int) string {
		t.Helper()
		data := t.TempDir()
		db, err := openRW(filepath.Join(data, File))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		for i, m := range migrations[:upTo] {
			if _, err := db.Exec(m.sql); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (?, 'then'); PRAGMA user_version = 1`, i+1); err != nil {
				t.Fatal(err)
			}
		}
		return data
	}
	master := func(t *testing.T, db *sql.DB) string {
		t.Helper()
		rows, err := db.Query(`SELECT type || ' ' || name || ' ' || COALESCE(sql, '') FROM sqlite_master ORDER BY type, name`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return strings.Join(out, "\n")
	}
	applied := func(t *testing.T, db *sql.DB) []string {
		t.Helper()
		rows, err := db.Query(`SELECT version || ' ' || applied_at FROM schema_migrations ORDER BY version`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		var out []string
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return out
	}

	fresh, err := OpenRecord(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fresh.Close() }()
	want := master(t, fresh)

	t.Run("a store the numbered migrations made is not migrated again and matches a fresh one", func(t *testing.T) {
		db, err := OpenRecord(numberedStore(t, len(numbered)))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		if got := applied(t, db); len(got) != len(migrations) || !slices.Equal(got[:5], []string{"1 then", "2 then", "3 then", "4 then", "5 then"}) {
			t.Fatalf("schema_migrations %q, want the five numbered rows untouched, then each later migration once", got)
		}
		if got := master(t, db); got != want {
			t.Fatalf("schema differs from a fresh store's:\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("a store part way through the numbered migrations gets the rest under their numbers", func(t *testing.T) {
		db, err := OpenRecord(numberedStore(t, 3))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		got := applied(t, db)
		if len(got) != len(migrations) || got[2] != "3 then" || !strings.HasPrefix(got[3], "4 ") || !strings.HasPrefix(got[4], "5 ") {
			t.Fatalf("schema_migrations %q", got)
		}
		if got := master(t, db); got != want {
			t.Fatalf("schema differs from a fresh store's:\n%s\nwant\n%s", got, want)
		}
	})

	t.Run("a later migration file is applied once, recorded by its time", func(t *testing.T) {
		db, err := OpenRecord(numberedStore(t, len(numbered)))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		later, err := loaded("migrations/20261203T0905-made-up.sql", []byte(`CREATE TABLE made_up (id INTEGER PRIMARY KEY);`))
		if err != nil {
			t.Fatal(err)
		}
		list := append(slices.Clone(migrations), later)
		for range 2 {
			if err := apply(db, list); err != nil {
				t.Fatal(err)
			}
		}
		got := applied(t, db)
		if len(got) != len(migrations)+1 || !strings.HasPrefix(got[len(got)-1], "202612030905 ") {
			t.Fatalf("schema_migrations %q, want 202612030905 once after the others", got)
		}
		if err := apply(db, migrations); err == nil || !strings.Contains(err.Error(), "202612030905") || !strings.Contains(err.Error(), "update ca") {
			t.Fatalf("a ca without the later migration: want a refusal naming it, got %v", err)
		}
	})

	t.Run("a migration file not named by its time is refused", func(t *testing.T) {
		for _, name := range []string{"migrations/0006-post-notes.sql", "migrations/20261203-post-notes.sql", "migrations/20261299T0905-post-notes.sql"} {
			if _, err := loaded(name, []byte(`SELECT 1;`)); err == nil {
				t.Errorf("%s: want an error", name)
			}
		}
	})
}

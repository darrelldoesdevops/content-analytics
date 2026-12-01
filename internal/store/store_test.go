package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

var now = time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)

func dataWithSheet(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	if _, _, err := raw.ImportSheet(data, "../../testdata/t01-sheet.csv", "t01", now); err != nil {
		t.Fatal(err)
	}
	return data
}

func enter(t *testing.T, data string, e raw.Entry, entered time.Time) {
	t.Helper()
	if _, err := raw.WriteManual(data, e, entered); err != nil {
		t.Fatal(err)
	}
}

func rebuilt(t *testing.T, data string) *sql.DB {
	t.Helper()
	if _, err := Rebuild(data); err != nil {
		t.Fatal(err)
	}
	db, err := Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func memoryStore(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := Build(db, raw.Set{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func tables(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	return out
}

type obsRow struct {
	status string
	value  sql.NullFloat64
	age    sql.NullFloat64
}

func observation(t *testing.T, db *sql.DB, post, checkIn, metric string) obsRow {
	t.Helper()
	var r obsRow
	err := db.QueryRow(`SELECT status, value, age_hours FROM observations WHERE post_id = ? AND check_in = ? AND metric = ?`,
		post, checkIn, metric).Scan(&r.status, &r.value, &r.age)
	if err != nil {
		t.Fatalf("%s %s %s: %v", post, checkIn, metric, err)
	}
	return r
}

func TestRebuild(t *testing.T) {
	t.Run("derives check-ins from the sheet", func(t *testing.T) {
		db := rebuilt(t, dataWithSheet(t))

		if r := observation(t, db, "t01-A1-tiktok", "24h", "views"); r.status != "read" || r.value.Float64 != 1500 || r.age.Float64 != 24.17 {
			t.Errorf("tiktok 24h views %+v, want 1500 read at 24.17h", r)
		}
		if r := observation(t, db, "t01-A1-youtube", "24h", "views"); r.status != "not_yet_read" || r.value.Valid || r.age.Valid {
			t.Errorf("youtube 24h views %+v, want missing: its only read, the 72h sheet's at 73h, is past the 48h limit", r)
		}
		if r := observation(t, db, "t01-A1-tiktok", "7d", "follows_attributed"); r.status != "read" || !r.value.Valid || r.value.Float64 != 0 {
			t.Errorf("a typed 0 must stay 0: %+v", r)
		}
		if r := observation(t, db, "t01-A1-tiktok", "7d", "profile_visits_attributed"); r.status != "not_yet_read" || r.value.Valid {
			t.Errorf("an unread number must be NULL and not_yet_read: %+v", r)
		}
		if r := observation(t, db, "t01-A1-instagram", "7d", "completion_percent"); r.status != "not_on_platform" || r.value.Valid {
			t.Errorf("instagram completion %+v", r)
		}

		var n int
		if err := db.QueryRow(`SELECT count(*) FROM numbers WHERE post_id = 't01-A1-tiktok' AND metric = 'views'`).Scan(&n); err != nil || n != 3 {
			t.Errorf("numbers keeps every read, including the 72h one: got %d %v", n, err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM observations WHERE value IS NULL AND status = 'read'`).Scan(&n); err != nil || n != 0 {
			t.Errorf("%d read observations without a value", n)
		}
	})

	t.Run("a read past the limit stays in numbers with its real age", func(t *testing.T) {
		db := rebuilt(t, dataWithSheet(t))
		var value, age float64
		err := db.QueryRow(`SELECT value, age_hours FROM numbers WHERE post_id = 't01-A1-youtube' AND metric = 'views'`).Scan(&value, &age)
		if err != nil || value != 2200 || age != 73 {
			t.Fatalf("numbers has youtube views %v at %vh (%v), want 2200 at 73h", value, age, err)
		}
		if r := observation(t, db, "t01-A1-youtube", "24h", "views"); r.status != "not_yet_read" || r.value.Valid {
			t.Fatalf("youtube 24h views %+v, want not_yet_read", r)
		}
	})

	t.Run("a manual read lands at its check-in and can set the publish time", func(t *testing.T) {
		data := dataWithSheet(t)
		var nums content.Numbers
		nums.Set("views", 640)
		pub := time.Date(2026, 1, 6, 17, 4, 0, 0, content.Pacific)
		enter(t, data, raw.Entry{Piece: "t01-A2", Platform: content.YouTube, ReadAt: time.Date(2026, 1, 7, 17, 30, 0, 0, content.Pacific),
			Source: content.Manual, PublishedAt: &pub, Numbers: nums}, now)
		db := rebuilt(t, data)

		if r := observation(t, db, "t01-A2-youtube", "24h", "views"); r.status != "read" || r.value.Float64 != 640 || r.age.Float64 != 24.43 {
			t.Errorf("got %+v, want 640 at 24.43h from the actual publish time", r)
		}
		var from string
		if err := db.QueryRow(`SELECT age_from FROM posts WHERE id = 't01-A2-youtube'`).Scan(&from); err != nil || from != "published" {
			t.Errorf("age_from %q %v", from, err)
		}
	})

	t.Run("a later entry of the same moment replaces the earlier one", func(t *testing.T) {
		data := dataWithSheet(t)
		readAt := time.Date(2026, 1, 7, 17, 30, 0, 0, content.Pacific)
		for i, v := range []float64{64, 640} {
			var nums content.Numbers
			nums.Set("views", v)
			enter(t, data, raw.Entry{Piece: "t01-A2", Platform: content.YouTube, ReadAt: readAt, Source: content.Manual, Numbers: nums}, now.Add(time.Duration(i)*time.Minute))
		}
		db := rebuilt(t, data)
		if r := observation(t, db, "t01-A2-youtube", "24h", "views"); r.value.Float64 != 640 {
			t.Errorf("got %+v, want the corrected 640", r)
		}
	})

	t.Run("a correction replaces the typo", func(t *testing.T) {
		data := dataWithSheet(t)
		var typo, fix content.Numbers
		typo.Set("views", 12340)
		fix.Set("views", 1234)
		e := raw.Entry{Piece: "t01-A2", Platform: content.YouTube, ReadAt: time.Date(2026, 1, 7, 17, 10, 0, 0, content.Pacific), Source: content.Manual, Numbers: typo}
		path, err := raw.WriteManual(data, e, e.ReadAt)
		if err != nil {
			t.Fatal(err)
		}
		e.ReadAt, e.Numbers, e.Replaces = e.ReadAt.Add(2*time.Minute), fix, path
		enter(t, data, e, e.ReadAt)
		db := rebuilt(t, data)
		if r := observation(t, db, "t01-A2-youtube", "24h", "views"); r.value.Float64 != 1234 {
			t.Fatalf("got %+v, want the corrected 1234", r)
		}
	})

	t.Run("refuses a read for an unknown post", func(t *testing.T) {
		data := dataWithSheet(t)
		var nums content.Numbers
		nums.Set("views", 1)
		enter(t, data, raw.Entry{Piece: "t01-Z9", Platform: content.TikTok, ReadAt: now, Source: content.Manual, Numbers: nums}, now)
		if _, err := Rebuild(data); err == nil {
			t.Fatal("a read for a Post no sheet lists was accepted")
		}
	})

	t.Run("a failed rebuild keeps the old store", func(t *testing.T) {
		data := dataWithSheet(t)
		rebuilt(t, data)
		bad := filepath.Join(data, "raw", "manual", "2026-01-20", "broken.json")
		if err := os.MkdirAll(filepath.Dir(bad), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bad, []byte("{"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Rebuild(data); err == nil {
			t.Fatal("a broken Raw read was accepted")
		}
		if _, err := os.Stat(filepath.Join(data, File)); err != nil {
			t.Fatalf("old store gone: %v", err)
		}
	})

	t.Run("from nothing is the same store", func(t *testing.T) {
		data := dataWithSheet(t)
		count := func() int {
			db := rebuilt(t, data)
			var n int
			if err := db.QueryRow(`SELECT count(*) FROM observations`).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}
		first := count()
		if err := os.Remove(filepath.Join(data, File)); err != nil {
			t.Fatal(err)
		}
		if second := count(); first != second || first == 0 {
			t.Fatalf("observations %d then %d", first, second)
		}
	})

	t.Run("carries its contract version", func(t *testing.T) {
		db := rebuilt(t, dataWithSheet(t))
		var v int
		if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil || v != ContractVersion {
			t.Fatalf("user_version %d %v", v, err)
		}
	})
}

func TestBuild(t *testing.T) {
	t.Run("check-ins carry their limit", func(t *testing.T) {
		db := memoryStore(t)
		for _, c := range []struct {
			name  string
			limit float64
		}{{"24h", 48}, {"7d", 216}, {"28d", 840}} {
			t.Run(c.name, func(t *testing.T) {
				var got float64
				if err := db.QueryRow(`SELECT limit_hours FROM check_ins WHERE name = ?`, c.name).Scan(&got); err != nil || got != c.limit {
					t.Errorf("%s limit_hours %v (%v), want %v", c.name, got, err, c.limit)
				}
			})
		}
	})

	t.Run("no column defaults", func(t *testing.T) {
		db := memoryStore(t)
		for _, table := range tables(t, db) {
			var n int
			err := db.QueryRow(`SELECT count(*) FROM pragma_table_info(?) WHERE dflt_value IS NOT NULL`, table).Scan(&n)
			if err != nil || n != 0 {
				t.Errorf("%s has %d column default(s); a missing number must never default to anything (%v)", table, n, err)
			}
		}
	})

	t.Run("contract tables describe every column", func(t *testing.T) {
		db := memoryStore(t)
		for _, table := range tables(t, db) {
			var listed int
			if err := db.QueryRow(`SELECT count(*) FROM contract_tables WHERE table_name = ?`, table).Scan(&listed); err != nil || listed != 1 {
				t.Errorf("table %s is not in contract_tables", table)
			}
			var undescribed, stale int
			if err := db.QueryRow(`SELECT count(*) FROM pragma_table_info(?) p WHERE NOT EXISTS
			(SELECT 1 FROM contract_columns c WHERE c.table_name = ? AND c.column_name = p.name)`, table, table).Scan(&undescribed); err != nil || undescribed != 0 {
				t.Errorf("%s has %d column(s) missing from contract_columns (%v)", table, undescribed, err)
			}
			if err := db.QueryRow(`SELECT count(*) FROM contract_columns c WHERE c.table_name = ? AND NOT EXISTS
			(SELECT 1 FROM pragma_table_info(?) p WHERE p.name = c.column_name)`, table, table).Scan(&stale); err != nil || stale != 0 {
				t.Errorf("contract_columns describes %d column(s) %s does not have (%v)", stale, table, err)
			}
		}
	})

	t.Run("rejects a missing number stored as zero", func(t *testing.T) {
		db := memoryStore(t)
		for _, stmt := range []string{
			`INSERT INTO pieces VALUES ('t01-A1', 't01', 'A1')`,
			`INSERT INTO posts VALUES ('t01-A1-tiktok', 't01-A1', 'tiktok', NULL, NULL, NULL, 'unknown')`,
		} {
			if _, err := db.Exec(stmt); err != nil {
				t.Fatal(err)
			}
		}
		for _, c := range []struct{ name, stmt string }{
			{"not yet read with a value", `INSERT INTO observations (post_id, check_in, metric, status, value) VALUES ('t01-A1-tiktok', '7d', 'likes', 'not_yet_read', 0)`},
			{"not on platform with a value", `INSERT INTO observations (post_id, check_in, metric, status, value) VALUES ('t01-A1-tiktok', '7d', 'saves', 'not_on_platform', 0)`},
			{"read without a value", `INSERT INTO observations (post_id, check_in, metric, status) VALUES ('t01-A1-tiktok', '7d', 'views', 'read')`},
			{"number without a value", `INSERT INTO numbers (post_id, metric, kind, source, read_at, as_of, raw_path) VALUES ('t01-A1-tiktok', 'views', 'poll', 'manual', 'x', 'x', 'x')`},
		} {
			t.Run(c.name, func(t *testing.T) {
				if _, err := db.Exec(c.stmt); err == nil {
					t.Errorf("accepted: %s", c.stmt)
				}
			})
		}
	})
}

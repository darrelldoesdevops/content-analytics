package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func dataWithHistory(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	for _, s := range []struct{ file, batch string }{{"t02-sheet.csv", "t02"}, {"t03-sheet.csv", "t03"}} {
		if _, _, err := raw.ImportSheet(data, "../../testdata/"+s.file, s.batch, now); err != nil {
			t.Fatal(err)
		}
	}
	return data
}

type multipleRow struct {
	value    float64
	baseline sql.NullFloat64
	posts    int
	multiple sql.NullFloat64
	status   string
}

func multipleOf(t *testing.T, db *sql.DB, post, checkIn, metric string) multipleRow {
	t.Helper()
	var r multipleRow
	err := db.QueryRow(`SELECT value, baseline, baseline_posts, multiple, status FROM multiples WHERE post_id = ? AND check_in = ? AND metric = ?`,
		post, checkIn, metric).Scan(&r.value, &r.baseline, &r.posts, &r.multiple, &r.status)
	if err != nil {
		t.Fatalf("%s %s %s: %v", post, checkIn, metric, err)
	}
	return r
}

func noMultiple(t *testing.T, db *sql.DB, post, checkIn, metric string) {
	t.Helper()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM multiples WHERE post_id = ? AND check_in = ? AND metric = ?`, post, checkIn, metric).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%s %s %s: %d row(s) %v, want none", post, checkIn, metric, n, err)
	}
}

func TestMultiples(t *testing.T) {
	db := rebuilt(t, dataWithHistory(t))

	t.Run("baseline is the median of the 30 most recent others, leaving out the batch", func(t *testing.T) {
		r := multipleOf(t, db, "t03-Q1-tiktok", "7d", "views")
		if r.value != 5100 || r.baseline.Float64 != 2550 || r.posts != 30 || r.multiple.Float64 != 2 || r.status != "multiple" {
			t.Fatalf("got %+v, want 5100 against 2550 from P11..P40", r)
		}
		if r := multipleOf(t, db, "t03-Q2-tiktok", "7d", "views"); r.baseline.Float64 != 2550 || r.multiple.Float64 != 1 {
			t.Fatalf("Q2 %+v: Q1 is in its Batch and must be left out", r)
		}
	})

	t.Run("no earlier post outside the batch gives no baseline yet", func(t *testing.T) {
		r := multipleOf(t, db, "t02-P40-tiktok", "7d", "views")
		if r.posts != 0 || r.baseline.Valid || r.multiple.Valid || r.status != "no_baseline_yet" {
			t.Fatalf("got %+v, want no baseline: Q1 and Q2 were published after it", r)
		}
		r = multipleOf(t, db, "t03-Q1-youtube", "7d", "views")
		if r.posts != 0 || r.baseline.Valid || r.multiple.Valid || r.status != "no_baseline_yet" {
			t.Fatalf("youtube %+v, want no baseline at all", r)
		}
	})

	t.Run("a baseline of 0 gives no baseline yet", func(t *testing.T) {
		for _, metric := range []string{"likes", "likes_per_view"} {
			r := multipleOf(t, db, "t03-Q1-tiktok", "7d", metric)
			if r.posts != 30 || !r.baseline.Valid || r.baseline.Float64 != 0 || r.multiple.Valid || r.status != "no_baseline_yet" {
				t.Errorf("%s %+v, want baseline 0 from 30 Posts and no multiple", metric, r)
			}
		}
	})

	t.Run("a not-read observation never enters a baseline", func(t *testing.T) {
		r := multipleOf(t, db, "t03-Q1-tiktok", "7d", "comments")
		if r.posts != 20 || r.baseline.Float64 != 10 || r.multiple.Float64 != 3 {
			t.Fatalf("got %+v, want only the 20 Posts with comments read", r)
		}
		noMultiple(t, db, "t03-Q2-tiktok", "7d", "comments")
		noMultiple(t, db, "t03-Q3-tiktok", "7d", "views")
	})

	t.Run("per-view metrics exist only where both numbers are read", func(t *testing.T) {
		r := multipleOf(t, db, "t03-Q1-tiktok", "7d", "follows_per_view")
		if r.value != 1 || r.baseline.Float64 != 1 || r.posts != 30 || r.multiple.Float64 != 1 {
			t.Fatalf("got %+v", r)
		}
		noMultiple(t, db, "t03-Q2-tiktok", "7d", "follows_per_view")
		noMultiple(t, db, "t03-Q2-tiktok", "7d", "comments_per_view")
		noMultiple(t, db, "t02-P01-tiktok", "7d", "comments_per_view")
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM multiples WHERE metric NOT IN (SELECT name FROM metrics UNION SELECT name FROM per_view_metrics)`).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%d row(s) with an unknown metric %v", n, err)
		}
	})

	t.Run("every read observation has a row", func(t *testing.T) {
		var n int
		err := db.QueryRow(`SELECT count(*) FROM observations o WHERE o.status = 'read' AND NOT EXISTS
			(SELECT 1 FROM multiples m WHERE m.post_id = o.post_id AND m.check_in = o.check_in AND m.metric = o.metric AND m.value = o.value)`).Scan(&n)
		if err != nil || n != 0 {
			t.Fatalf("%d read observation(s) without a multiples row %v", n, err)
		}
	})

	t.Run("benchmarks are listed with source and unit", func(t *testing.T) {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM benchmarks WHERE source IN ('Maria Wendt', 'Lana Kearney') AND unit <> ''`).Scan(&n); err != nil || n < 7 {
			t.Fatalf("%d benchmark(s) %v", n, err)
		}
		var low float64
		if err := db.QueryRow(`SELECT low FROM benchmarks WHERE metric = 'comments_per_view' AND source = 'Maria Wendt'`).Scan(&low); err != nil || low != 1 {
			t.Fatalf("comments per view %v %v", low, err)
		}
	})
}

func TestMultiplesFromNothing(t *testing.T) {
	data := dataWithHistory(t)
	snapshot := func() []string {
		db := rebuilt(t, data)
		rows, err := db.Query(`SELECT post_id || check_in || metric || value || COALESCE(baseline, '') || baseline_posts || COALESCE(multiple, '') || status FROM multiples ORDER BY 1`)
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
	first := snapshot()
	if err := os.Remove(filepath.Join(data, File)); err != nil {
		t.Fatal(err)
	}
	second := snapshot()
	if len(first) == 0 || len(first) != len(second) {
		t.Fatalf("%d rows then %d", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("row %d: %s then %s", i, first[i], second[i])
		}
	}
}

func TestMultiplesRejectsZeroForMissing(t *testing.T) {
	db := memoryStore(t)
	for _, stmt := range []string{
		`INSERT INTO pieces VALUES ('t01-A1', 't01', 'A1')`,
		`INSERT INTO posts (id, piece_id, platform, url, planned_publish_at, published_at, age_from) VALUES ('t01-A1-tiktok', 't01-A1', 'tiktok', NULL, NULL, NULL, 'unknown')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ name, stmt string }{
		{"multiple 0 with no baseline", `INSERT INTO multiples VALUES ('t01-A1-tiktok', '7d', 'views', 5, NULL, 0, 0, 'multiple')`},
		{"multiple on a thin baseline", `INSERT INTO multiples VALUES ('t01-A1-tiktok', '7d', 'views', 5, 2, 4, 2.5, 'multiple')`},
		{"multiple on a baseline of 0", `INSERT INTO multiples VALUES ('t01-A1-tiktok', '7d', 'views', 5, 0, 30, 0, 'multiple')`},
		{"no baseline yet with a multiple", `INSERT INTO multiples VALUES ('t01-A1-tiktok', '7d', 'views', 5, 2, 30, 2.5, 'no_baseline_yet')`},
		{"baseline 0 for no posts", `INSERT INTO multiples VALUES ('t01-A1-tiktok', '7d', 'views', 5, 0, 0, NULL, 'no_baseline_yet')`},
		{"missing value", `INSERT INTO multiples VALUES ('t01-A1-tiktok', '7d', 'views', NULL, NULL, 0, NULL, 'no_baseline_yet')`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := db.Exec(c.stmt); err == nil {
				t.Errorf("accepted: %s", c.stmt)
			}
		})
	}
}

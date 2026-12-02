package youtube_test

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func bySource(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT post_id, day, traffic_source_type, COALESCE(traffic_source, ''), impressions, quote(click_through_percent), report_id FROM youtube_reach_by_source ORDER BY 1, 2, 3`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var post, day, source, name, ctr, report string
		var impressions float64
		if err := rows.Scan(&post, &day, &source, &name, &impressions, &ctr, &report); err != nil {
			t.Fatal(err)
		}
		out = append(out, strings.Join([]string{post, day, source, name, strconv.FormatFloat(impressions, 'f', -1, 64), ctr, report}, " "))
	}
	return out
}

func TestReachBySource(t *testing.T) {
	w := reachWorld(t, reachFixtures)
	w.pass(t, firstReach)

	t.Run("rows fold into impressions and click-through per Post, source and day", func(t *testing.T) {
		want := []string{
			"youtubeRch00000001-youtube 2026-01-05 24 Shorts 1000 2 madeUpReach0105",
			"youtubeRch00000001-youtube 2026-01-05 3 Browse features 500 6 madeUpReach0105",
			"youtubeRch00000001-youtube 2026-01-07 5 YouTube search 200 3 madeUpReach0107",
			"youtubeRch00000002-youtube 2026-01-09 7 Suggested videos 250 8 madeUpReach0109",
		}
		if got := bySource(t, w.db); !slices.Equal(got, want) {
			t.Fatalf("by source:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("7d totals once every day through the Check-in's day is kept", func(t *testing.T) {
		if o := w.observation(t, "youtubeRch00000001-youtube", "7d", "thumbnail_impressions"); !o.is(1700, "daily", "2026-01-13T08:00:00Z") {
			t.Fatalf("Rch00000001 7d impressions %+v", o)
		}
		if o := w.observation(t, "youtubeRch00000001-youtube", "7d", "thumbnail_ctr_percent"); !o.is(3.29, "daily", "2026-01-13T08:00:00Z") {
			t.Fatalf("Rch00000001 7d click-through %+v", o)
		}
		if o := w.observation(t, "youtubeRch00000001-youtube", "28d", "thumbnail_impressions"); o.status != "not_yet_read" || o.value.Valid {
			t.Fatalf("Rch00000001 28d impressions %+v", o)
		}
	})

	w.pass(t, secondReach)

	t.Run("a backfill with the same start and a newer createTime wins", func(t *testing.T) {
		got := bySource(t, w.db)
		if !slices.Contains(got, "youtubeRch00000001-youtube 2026-01-07 5 YouTube search 300 4 madeUpReach0107b") || slices.ContainsFunc(got, func(s string) bool { return strings.HasSuffix(s, " madeUpReach0107") }) {
			t.Fatalf("by source:\n%s", strings.Join(got, "\n"))
		}
		if o := w.observation(t, "youtubeRch00000001-youtube", "7d", "thumbnail_impressions"); !o.is(1800, "daily", "2026-01-13T08:00:00Z") {
			t.Fatalf("Rch00000001 7d impressions %+v", o)
		}
		if o := w.observation(t, "youtubeRch00000001-youtube", "7d", "thumbnail_ctr_percent"); !o.is(3.44, "daily", "") {
			t.Fatalf("Rch00000001 7d click-through %+v", o)
		}
	})

	t.Run("a day with no file leaves the 7d totals missing, never 0", func(t *testing.T) {
		for _, m := range []string{"thumbnail_impressions", "thumbnail_ctr_percent"} {
			if o := w.observation(t, "youtubeRch00000002-youtube", "7d", m); o.status != "not_yet_read" || o.value.Valid {
				t.Fatalf("Rch00000002 7d %s %+v with 2026-01-14 unkept", m, o)
			}
		}
	})

	t.Run("ca rebuild gives the same rows", func(t *testing.T) {
		data := t.TempDir()
		if err := os.CopyFS(filepath.Join(data, "raw"), os.DirFS(filepath.Join(w.data, "raw"))); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Rebuild(data); err != nil {
			t.Fatal(err)
		}
		db, err := store.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		if got, want := bySource(t, db), bySource(t, w.db); !slices.Equal(got, want) {
			t.Fatalf("rebuilt:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		q := `SELECT group_concat(post_id || ' ' || metric || ' ' || value, '; ') FROM (SELECT * FROM numbers WHERE metric LIKE 'thumbnail%' ORDER BY 1, 2)`
		var got, want string
		if err := db.QueryRow(q).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if err := w.db.QueryRow(q).Scan(&want); err != nil || got != want {
			t.Fatalf("rebuilt numbers %q, want %q (%v)", got, want, err)
		}
	})
}

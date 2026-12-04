package youtube_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLiveConcurrents(t *testing.T) {
	w := newWorld(t, fixtures)
	w.pass(t, firstPass)
	w.pass(t, secondPass)

	t.Run("a live Post gets its peak and average concurrent viewers with its 7d daily totals", func(t *testing.T) {
		if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "peak_concurrent_viewers"); !o.is(57, "daily", "2026-01-15T08:00:00Z") {
			t.Fatalf("Live0000003 7d peak %+v", o)
		}
		if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "average_concurrent_viewers"); !o.is(31, "daily", "2026-01-15T08:00:00Z") {
			t.Fatalf("Live0000003 7d average %+v", o)
		}
	})

	t.Run("other Posts have them as not on platform, never 0", func(t *testing.T) {
		for _, post := range []string{"youtubeLong0000002-youtube", "youtubeShrt0000001-youtube"} {
			for _, m := range []string{"peak_concurrent_viewers", "average_concurrent_viewers"} {
				if o := w.observation(t, post, "7d", m); o.status != "not_on_platform" || o.value.Valid {
					t.Errorf("%s 7d %s %+v", post, m, o)
				}
			}
		}
		var zeros int
		if err := w.db.QueryRow(`SELECT count(*) FROM raw_read_numbers WHERE metric LIKE '%concurrent%' AND value = 0`).Scan(&zeros); err != nil || zeros != 0 {
			t.Fatalf("%d concurrent numbers stored as 0 (%v)", zeros, err)
		}
	})

	t.Run("asks only for live Posts in the daily history window", func(t *testing.T) {
		var asked []string
		for _, rel := range archived(t, w.data, "list.json") {
			b, err := os.ReadFile(filepath.Join(w.data, rel))
			if err != nil {
				t.Fatal(err)
			}
			var r struct {
				Live []struct{ Video string } `json:"live"`
			}
			if err := json.Unmarshal(b, &r); err != nil {
				t.Fatal(err)
			}
			for _, l := range r.Live {
				asked = append(asked, l.Video)
			}
		}
		if !slices.Equal(asked, []string{"Live0000003"}) {
			t.Fatalf("asked for the concurrents of %v, want only Live0000003 on the second pass", asked)
		}
	})

	t.Run("the metrics catalog names the type", func(t *testing.T) {
		var types, kind string
		var same bool
		if err := w.db.QueryRow(`SELECT post_types, typeof(post_types), post_types = '["live"]' FROM metrics WHERE name = 'peak_concurrent_viewers'`).Scan(&types, &kind, &same); err != nil || types != `["live"]` || kind != "text" || !same {
			t.Fatalf("post_types %q stored as %s, equal to '[\"live\"]' in SQL: %v (%v); want JSON array text", types, kind, same, err)
		}
		var none int
		if err := w.db.QueryRow(`SELECT count(*) FROM metrics WHERE name = 'views' AND post_types IS NULL`).Scan(&none); err != nil || none != 1 {
			t.Fatalf("views post_types is not NULL (%v)", err)
		}
	})
}

func archived(t *testing.T, data, name string) []string {
	t.Helper()
	found, err := filepath.Glob(filepath.Join(data, "raw", "youtube", "*", "*-"+name))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, f := range found {
		rel, err := filepath.Rel(data, f)
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, rel)
	}
	return out
}

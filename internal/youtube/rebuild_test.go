package youtube_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func TestRebuildFromArchive(t *testing.T) {
	data := t.TempDir()
	if err := os.CopyFS(filepath.Join(data, "raw"), os.DirFS("../../testdata/youtube/raw")); err != nil {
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

	for _, c := range []struct {
		post, metric, kind, asOf, rawPath string
		value                             float64
	}{
		{"youtubeShrt0000001-youtube", "views", "poll", "2026-01-14T02:00:00Z", "raw/youtube/2026-01-13/180000-read.json", 3150},
		{"youtubeShrt0000001-youtube", "likes", "poll", "2026-01-14T02:00:00Z", "raw/youtube/2026-01-13/180000-read.json", 96},
		{"youtubeShrt0000001-youtube", "views", "daily", "2026-01-07T08:00:00Z", "raw/youtube/2026-01-20/090000-list.json", 900 + 640},
		{"youtubeShrt0000001-youtube", "engaged_views", "daily", "2026-01-13T08:00:00Z", "raw/youtube/2026-01-20/090000-list.json", 2280},
		{"youtubeShrt0000001-youtube", "shares", "daily", "2026-01-13T08:00:00Z", "raw/youtube/2026-01-20/090000-list.json", 22 + 16 + 10 + 7 + 5 + 4 + 3 + 2},
		{"youtubeLive0000003-youtube", "views", "daily", "2026-01-15T08:00:00Z", "raw/youtube/2026-01-20/090000-list.json", 713},
		{"youtubeShrt0000004-youtube", "comments", "poll", "2026-01-20T17:00:00Z", "raw/youtube/2026-01-20/090000-read.json", 27},
	} {
		var value float64
		var source, rawPath string
		err := db.QueryRow(`SELECT value, source, raw_path FROM numbers WHERE post_id = ? AND metric = ? AND kind = ? AND as_of = ?`, c.post, c.metric, c.kind, c.asOf).Scan(&value, &source, &rawPath)
		if err != nil || value != c.value || source != "api" || rawPath != c.rawPath {
			t.Errorf("%s %s %s as of %s: %v from %s %s (%v), want %v from api %s", c.post, c.metric, c.kind, c.asOf, value, source, rawPath, err, c.value, c.rawPath)
		}
	}

	var n int
	if err := db.QueryRow(`SELECT count(*) FROM numbers WHERE post_id = 'youtubeShrt0000004-youtube' AND metric = 'likes'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a hidden like count became %d numbers (%v)", n, err)
	}
	if err := db.QueryRow(`SELECT count(*) FROM posts WHERE post_type IS NOT NULL`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("%d typed posts (%v)", n, err)
	}
}

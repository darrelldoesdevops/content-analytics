package main

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func TestBaselinesByPostType(t *testing.T) {
	if testing.Short() {
		t.Skip("builds ca")
	}
	data := t.TempDir()
	if out, err := caBinary(t, buildCa(t, "verify"), "2026-01-10 09:00", "pass", "--youtube", "../../testdata/pass/youtube-types", "--no-push", "--data", data); err != nil {
		t.Fatalf("pass: %v\n%s", err, out)
	}
	jan10 := time.Date(2026, 1, 10, 9, 0, 0, 0, content.Pacific)

	t.Run("multiples hold the type each Baseline compares, NULL when unknown", func(t *testing.T) {
		db, err := store.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		rows, err := db.Query(`SELECT post_id, quote(baseline_type), baseline_posts, quote(round(multiple, 2)) FROM multiples WHERE check_in = '7d' AND metric = 'views' ORDER BY post_id`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		var got []string
		for rows.Next() {
			var post, typ, multiple string
			var n int
			if err := rows.Scan(&post, &typ, &n, &multiple); err != nil {
				t.Fatal(err)
			}
			got = append(got, fmt.Sprintf("%s %s %d %s", post, typ, n, multiple))
		}
		want := "[youtubeLive0000001-youtube 'live' 0 NULL youtubeLive0000002-youtube 'live' 1 NULL youtubeLive0000003-youtube 'live' 2 NULL youtubeLive0000004-youtube 'live' 3 NULL youtubeLive0000005-youtube 'live' 4 NULL youtubeLive0000008-youtube 'live' 5 3.0 youtubeShrt0000006-youtube 'short' 0 NULL youtubeUnkn0000007-youtube NULL 6 1.71]"
		if fmt.Sprint(got) != want {
			t.Fatalf("got  %v\nwant %s", got, want)
		}
	})

	t.Run("ca show prints the type next to each Baseline", func(t *testing.T) {
		lineWith(t, mustCa(t, jan10, "show", "youtubeShrt0000006-youtube", "--data", data), "7d", "views", "3000", "—", "short", "no", "baseline", "yet")
		lineWith(t, mustCa(t, jan10, "show", "youtubeLive0000008-youtube", "--data", data), "7d", "views", "900", "300", "(5", "posts)", "live", "3.0×")
		lineWith(t, mustCa(t, jan10, "show", "youtubeUnkn0000007-youtube", "--data", data), "7d", "views", "600", "350", "(6", "posts)", "type", "unknown", "1.7×")
	})

	t.Run("ca serve gives each number its Baseline's type", func(t *testing.T) {
		s := served{t, data}
		views := func(piece string) map[string]any {
			return numberOf(t, cell(t, s.ok(jan10, "/api/pieces/"+piece), piece+"-youtube", "7d"), "views")
		}
		want(t, views("youtubeShrt0000006"), "baseline_type", "short", "baseline_posts", 0, "multiple_missing", "no baseline yet")
		want(t, views("youtubeLive0000008"), "baseline_type", "live", "baseline", 300, "multiple", 3)
		want(t, views("youtubeUnkn0000007"), "baseline_type", nil, "baseline_type_missing", "type unknown", "baseline", 350, "baseline_posts", 6)
	})
}

func TestLiveOnlyNumberTypedForAShortGetsANote(t *testing.T) {
	jan10 := time.Date(2026, 1, 10, 9, 0, 0, 0, content.Pacific)
	published := jan10.AddDate(0, 0, -3)
	var listed []raw.Listed
	for key, typ := range map[string]content.PostType{"Shrt0000006": content.Short, "Live0000008": content.Live, "Unkn0000007": ""} {
		listed = append(listed, raw.Listed{Platform: content.YouTube, Type: typ, Key: key, URL: "https://www.youtube.com/watch?v=" + key, PublishedAt: &published, Path: "raw/youtube/2026-01-10/090000-list.json"})
	}
	data := t.TempDir()
	db, err := store.OpenRecord(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Write(db, store.Change{Parts: raw.Parts{Listed: listed}}, jan10); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	out := mustCa(t, jan10, "read", "youtubeShrt0000006", "youtube", "--peak-concurrent-viewers", "40", "--saves", "3", "--no-push", "--data", data)
	for _, note := range []string{
		"note: peak_concurrent_viewers is not listed for youtube short Posts; it is kept anyway",
		"note: saves is not listed for youtube; it is kept anyway",
	} {
		if !strings.Contains(out, note) {
			t.Fatalf("no %q in:\n%s", note, out)
		}
	}
	for _, piece := range []string{"youtubeLive0000008", "youtubeUnkn0000007"} {
		if out := mustCa(t, jan10, "read", piece, "youtube", "--peak-concurrent-viewers", "40", "--no-push", "--data", data); strings.Contains(out, "note:") {
			t.Fatalf("%s may have the peak, so no note is due:\n%s", piece, out)
		}
	}
}

func TestUntypedPlatformsKeepTheirBaselines(t *testing.T) {
	data := servedData(t)
	s := served{t, data}
	mar28 := time.Date(2026, 3, 28, 9, 0, 0, 0, content.Pacific)

	t.Run("ca serve marks the type unknown and keeps the Baseline", func(t *testing.T) {
		c := cell(t, s.ok(mar28, "/api/pieces/t03-Q1"), "t03-Q1-tiktok", "7d")
		want(t, numberOf(t, c, "views"), "baseline", 2550, "baseline_posts", 30, "multiple", 2, "baseline_type", nil, "baseline_type_missing", "type unknown")
		saves := numberOf(t, c, "saves")
		if v, ok := saves["baseline_type"]; !ok || v != nil {
			t.Fatalf("an unread number's baseline_type should be present and null: %v", saves)
		}
	})

	t.Run("ca show prints no type on a Platform without types", func(t *testing.T) {
		line := lineWith(t, mustCa(t, mar28, "show", "t03-Q1-tiktok", "--data", data), "7d", "views", "5100", "2550", "(30", "posts)", "—", "2.0×")
		if strings.Contains(line, "unknown") {
			t.Fatalf("TikTok has no types, so its TYPE is —: %q", line)
		}
	})
}

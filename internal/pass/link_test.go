package pass_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func TestListedByPlannedTime(t *testing.T) {
	dir := t.TempDir()
	fixture := `{"posts": [
		{"platform": "instagram", "id": "ig-a1", "url": "https://example.com/instagram/a1", "published_at": "2026-01-05T17:08:00-08:00"},
		{"platform": "instagram", "id": "ig-c1", "url": "https://example.com/instagram/c1", "published_at": "2026-01-13T17:30:00-08:00"}
	], "numbers": {"https://example.com/instagram/a1": {"views": 640}}}`
	if err := os.WriteFile(filepath.Join(dir, "platform.json"), []byte(fixture), 0o644); err != nil {
		t.Fatal(err)
	}
	data := sheetData(t)
	res, err := runPass(t, data, []pass.Collector{fakeCollector(t, dir)}, clock(passTime))
	if err != nil {
		t.Fatal(err)
	}
	s := res.Attempts[0].Source
	if !slices.Equal(s.NewPosts, []string{"instagramigc1-instagram"}) {
		t.Fatalf("new Posts %v", s.NewPosts)
	}
	if len(s.Notes) != 2 ||
		!strings.Contains(s.Notes[0], "t01-A1-instagram https://example.com/instagram/a1: matched by planned time: planned 2026-01-05 17:00 PT, published 2026-01-05 17:08 PT") ||
		!strings.Contains(s.Notes[1], "instagramigc1-instagram https://example.com/instagram/c1: its own Piece outside any Batch: no Piece on instagram planned within 15 minutes of 2026-01-13 17:30 PT") {
		t.Fatalf("notes %q", s.Notes)
	}
	if !slices.ContainsFunc(s.Archived, func(p string) bool { return strings.HasPrefix(p, "raw/link/2026-01-13/") }) {
		t.Fatalf("the match was not archived: %v", s.Archived)
	}

	var by, url string
	if err := withStore(t, data).QueryRow(`SELECT source, url FROM post_links WHERE post_id = 't01-A1-instagram'`).Scan(&by, &url); err != nil || by != "planned_time" || url != "https://example.com/instagram/a1" {
		t.Fatalf("post_links has %q %q (%v)", by, url, err)
	}

	sheet := filepath.Join(t.TempDir(), "t02.csv")
	csv := "post,platform,planned_publish_at,actual_publish_at,url,snapshot,due_at,observed_at,actual_age_hours,views\nB1,instagram,2026-01-05T17:05:00-08:00,,,24h,2026-01-06T17:05:00-08:00,,,\nC1,instagram,2026-01-13T17:25:00-08:00,,,24h,2026-01-14T17:25:00-08:00,,,\n"
	if err := os.WriteFile(sheet, []byte(csv), 0o644); err != nil {
		t.Fatal(err)
	}
	rel, _, err := raw.ImportSheet(data, sheet, "t02", passTime)
	if err != nil {
		t.Fatal(err)
	}
	parts, err := raw.ArchivedParts(data, rel)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Write(withStore(t, data), store.Change{Parts: parts}, passTime); err != nil {
		t.Fatal(err)
	}

	set, err := loadSet(t, data)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range set.Posts {
		if p.ID == "t01-A1-instagram" && p.URL != "https://example.com/instagram/a1" {
			t.Fatalf("a later sheet undid the match: t01-A1-instagram links %q", p.URL)
		}
		if p.ID == "t02-B1-instagram" && p.URL != "" {
			t.Fatalf("t02-B1-instagram took the link %q", p.URL)
		}
	}
	read := false
	for _, r := range set.Reads {
		read = read || r.Post == "t01-A1-instagram"
	}
	if !read {
		t.Fatal("the matched Post's 7d Check-in was not read")
	}

	for _, p := range set.Posts {
		if p.ID == "t02-C1-instagram" && p.URL != "" {
			t.Fatalf("loading matched the earlier Piece of its own by time: %q", p.URL)
		}
	}

	res, err = runPass(t, data, []pass.Collector{fakeCollector(t, dir)}, clock(passTime.AddDate(0, 0, 1)))
	if err != nil {
		t.Fatal(err)
	}
	s = res.Attempts[0].Source
	if len(s.NewPosts) != 0 || len(s.Notes) != 1 || !strings.HasPrefix(s.Notes[0], "t02-C1-instagram https://example.com/instagram/c1: matched by planned time") {
		t.Fatalf("a later pass: notes %q, new %v", s.Notes, s.NewPosts)
	}
	if err := withStore(t, data).QueryRow(`SELECT source FROM post_links WHERE post_id = 't02-C1-instagram'`).Scan(&by); err != nil || by != "planned_time" {
		t.Fatalf("the later match was not recorded: %q (%v)", by, err)
	}
	if set, err = loadSet(t, data); err != nil {
		t.Fatal(err)
	}
	for _, p := range set.Posts {
		if p.ID == "instagramigc1-instagram" {
			t.Fatal("the Piece of its own stayed after the recorded match")
		}
	}
}

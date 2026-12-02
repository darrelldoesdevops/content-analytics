package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func TestLink(t *testing.T) {
	imported := time.Date(2026, 1, 5, 9, 0, 0, 0, content.Pacific)

	t.Run("links a Post with no number, and a later link replaces it", func(t *testing.T) {
		bare, data := dataClone(t)
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, imported.Add(time.Hour), "link", "A1", "instagram", "https://example.com/instagram/wrong", "--data", data)
		lineWith(t, out, "linked", "t01-A1-instagram", "https://example.com/instagram/wrong")
		lineWith(t, out, "committed", "and", "pushed")
		if got := gitOut(t, bare, "log", "--format=%s", "-1", "main"); got != "link t01-A1-instagram" {
			t.Fatalf("remote head %q", got)
		}
		files := gitOut(t, data, "show", "--name-only", "--format=", "HEAD")
		if !strings.Contains(files, "raw/link/2026-01-05/") || !strings.Contains(files, "store.sql") {
			t.Fatalf("link commit holds:\n%s", files)
		}

		mustCa(t, imported.Add(2*time.Hour), "link", "t01-A1", "instagram", "https://example.com/instagram/a1", "--no-push", "--data", data)
		out = mustCa(t, imported.Add(2*time.Hour), "show", "t01-A1-instagram", "--data", data)
		lineWith(t, out, "t01-A1-instagram", "https://example.com/instagram/a1")

		out = mustCa(t, imported.Add(3*time.Hour), "link", "A1", "instagram", "https://www.example.com/instagram/a1/", "--no-push", "--data", data)
		lineWith(t, out, "t01-A1-instagram", "already", "links")
		lineWith(t, out, "committed")

		db, err := store.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		var links string
		if err := db.QueryRow(`SELECT group_concat(url, ' ') FROM (SELECT url FROM post_links WHERE post_id = 't01-A1-instagram' ORDER BY id)`).Scan(&links); err != nil {
			t.Fatal(err)
		}
		if links != "https://example.com/instagram/wrong https://example.com/instagram/a1 https://www.example.com/instagram/a1/" {
			t.Fatalf("post_links keeps %q", links)
		}
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM raw_read_numbers`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		before := n
		if err := db.QueryRow(`SELECT count(*) FROM numbers WHERE post_id = 't01-A1-instagram'`).Scan(&n); err != nil || n != 0 {
			t.Fatalf("a link made %d numbers (%v); %d Raw read numbers", n, err, before)
		}
	})

	t.Run("refuses a link another Batch's Post holds, and an unknown Piece", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		if out, err := ca(t, imported, "link", "A1", "tiktok", "https://example.com/tiktok/a2", "--data", data); err == nil || !strings.Contains(err.Error(), "t01-A2-tiktok") {
			t.Fatalf("linked A2's link to A1: %v\n%s", err, out)
		}
		if _, err := ca(t, imported, "link", "Z9", "tiktok", "https://example.com/tiktok/z9", "--data", data); err == nil {
			t.Fatal("linked an unknown Piece")
		}
		if _, err := ca(t, imported, "link", "A1", "instagram", "example.com/a1", "--data", data); err == nil {
			t.Fatal("linked a link without a scheme")
		}
		if _, err := ca(t, imported, "link", "A1", "tiktok", "https://www.instagram.com/reel/DgTmbefDtZ2/", "--data", data); err == nil || !strings.Contains(err.Error(), "is a instagram link, not tiktok") {
			t.Fatalf("linked an Instagram link to a TikTok Post: %v", err)
		}
	})

	t.Run("overrides a link a pass matched by planned time", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		dir := t.TempDir()
		fixture := `{"posts": [{"platform": "instagram", "id": "ig-a1", "url": "https://example.com/instagram/a1", "published_at": "2026-01-05T17:08:00-08:00"}]}`
		if err := os.WriteFile(filepath.Join(dir, "platform.json"), []byte(fixture), 0o644); err != nil {
			t.Fatal(err)
		}
		day := time.Date(2026, 1, 6, 9, 0, 0, 0, content.Pacific)
		out := mustCa(t, day, "pass", "--fake", dir, "--no-push", "--data", data)
		lineWith(t, out, "note:", "t01-A1-instagram", "matched", "by", "planned", "time:")
		mustCa(t, day.Add(time.Minute), "read", "A1", "instagram", "--likes", "7", "--at", "2026-01-06 08:30", "--no-push", "--data", data)

		out = mustCa(t, day.Add(2*time.Minute), "link", "A2", "instagram", "https://example.com/instagram/a1", "--no-push", "--data", data)
		lineWith(t, out, "t01-A2-instagram", "takes", "the", "link", "from", "t01-A1-instagram,")
		lineWith(t, out, "moved", "t01-A1-instagram", "t01-A2-instagram")

		db, err := store.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		var a1, a2 string
		if err := db.QueryRow(`SELECT COALESCE((SELECT url FROM posts WHERE id = 't01-A1-instagram'), ''), COALESCE((SELECT url FROM posts WHERE id = 't01-A2-instagram'), '')`).Scan(&a1, &a2); err != nil || a1 != "" || a2 != "https://example.com/instagram/a1" {
			t.Fatalf("A1 links %q, A2 links %q (%v)", a1, a2, err)
		}
		var sources string
		if err := db.QueryRow(`SELECT group_concat(source, ' ') FROM (SELECT source FROM post_links ORDER BY id)`).Scan(&sources); err != nil || sources != "planned_time by_hand" {
			t.Fatalf("post_links sources %q (%v)", sources, err)
		}
		var likes string
		if err := db.QueryRow(`SELECT group_concat(post_id || '=' || value, ' ') FROM numbers WHERE metric = 'likes' AND post_id LIKE '%instagram'`).Scan(&likes); err != nil || likes != "t01-A2-instagram=7" {
			t.Fatalf("typed likes counted as %q (%v)", likes, err)
		}
	})

	t.Run("merges a Piece an earlier pass made, moving its reads", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		day := time.Date(2026, 1, 14, 18, 0, 0, 0, content.Pacific)
		out := mustCa(t, day, "pass", "--fake", fakeDir, "--no-push", "--data", data)
		lineWith(t, out, "note:", "instagramigc1-instagram", "its", "own", "Piece")
		mustCa(t, day.Add(time.Minute), "read", "instagramigc1", "instagram", "--likes", "4", "--at", "2026-01-14 17:45", "--no-push", "--data", data)

		out = mustCa(t, day.Add(2*time.Minute), "link", "A2", "instagram", "https://example.com/instagram/c1", "--no-push", "--data", data)
		lineWith(t, out, "moved", "instagramigc1-instagram", "t01-A2-instagram")

		db, err := store.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM posts WHERE id = 'instagramigc1-instagram'`).Scan(&n); err != nil || n != 0 {
			t.Fatalf("the Piece of its own stayed (%v)", err)
		}
		var views, likes float64
		if err := db.QueryRow(`SELECT value FROM numbers WHERE post_id = 't01-A2-instagram' AND metric = 'views'`).Scan(&views); err != nil || views != 40 {
			t.Fatalf("the collector's views %v (%v)", views, err)
		}
		if err := db.QueryRow(`SELECT value FROM numbers WHERE post_id = 't01-A2-instagram' AND metric = 'likes'`).Scan(&likes); err != nil || likes != 4 {
			t.Fatalf("the typed likes %v (%v)", likes, err)
		}
		var replaced string
		if err := db.QueryRow(`SELECT o.post_id FROM raw_reads r JOIN raw_reads o ON o.id = r.replaces_id WHERE r.post_id = 't01-A2-instagram'`).Scan(&replaced); err != nil || replaced != "instagramigc1-instagram" {
			t.Fatalf("the typed read was not replaced on the linked Post: %q (%v)", replaced, err)
		}
		var published string
		if err := db.QueryRow(`SELECT published_at FROM posts WHERE id = 't01-A2-instagram'`).Scan(&published); err != nil || !strings.HasPrefix(published, "2026-01-14T01:30:00") {
			t.Fatalf("published %q (%v)", published, err)
		}
		_ = db.Close()

		mustCa(t, day.Add(3*time.Minute), "rebuild", "--force", "--no-push", "--data", data)
		out = mustCa(t, day.Add(3*time.Minute), "show", "t01-A2-instagram", "--data", data)
		lineWith(t, out, "t01-A2-instagram", "https://example.com/instagram/c1")
	})

	t.Run("rebuild refuses a read moved to another Post with no link", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		day := time.Date(2026, 1, 14, 18, 0, 0, 0, content.Pacific)
		mustCa(t, day, "pass", "--fake", fakeDir, "--no-push", "--data", data)
		out := mustCa(t, day.Add(time.Minute), "read", "instagramigc1", "instagram", "--likes", "4", "--at", "2026-01-14 17:45", "--no-push", "--data", data)
		typed := strings.Fields(strings.TrimPrefix(lineWith(t, out, "wrote"), "wrote "))[0]

		var n content.Numbers
		n.Set("likes", 4)
		forged := raw.Entry{Piece: "t01-A2", Platform: content.Instagram, ReadAt: day.Add(-15 * time.Minute), Source: content.Manual, Replaces: typed, Numbers: n}
		if _, err := raw.WriteManual(data, forged, day.Add(2*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if out, err := ca(t, day.Add(3*time.Minute), "rebuild", "--force", "--no-push", "--data", data); err == nil || !strings.Contains(err.Error(), "no recorded link moved") {
			t.Fatalf("rebuild took a read moved with no link: %v\n%s", err, out)
		}
	})
}

package store

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func TestPostTypes(t *testing.T) {
	at := time.Date(2026, 1, 13, 9, 0, 0, 0, content.Pacific)
	published := at.AddDate(0, 0, -3)
	listing := raw.Parts{Listed: []raw.Listed{
		{Platform: content.YouTube, Type: content.Short, Key: "Shrt0000001", URL: "https://www.youtube.com/watch?v=Shrt0000001", PublishedAt: &published, Path: "raw/youtube/2026-01-13/090000-list.json"},
		{Platform: content.YouTube, Type: content.LongForm, Key: "Long0000002", URL: "https://www.youtube.com/watch?v=Long0000002", PublishedAt: &published, Path: "raw/youtube/2026-01-13/090000-list.json"},
		{Platform: content.YouTube, Type: content.Live, Key: "Live0000003", URL: "https://www.youtube.com/watch?v=Live0000003", PublishedAt: &published, Path: "raw/youtube/2026-01-13/090000-list.json"},
		{Platform: content.YouTube, Key: "Unkn0000004", URL: "https://www.youtube.com/watch?v=Unkn0000004", PublishedAt: &published, Path: "raw/youtube/2026-01-13/090000-list.json"},
	}}
	types := func(t *testing.T, db *sql.DB, table, key string) string {
		t.Helper()
		var got []string
		rows, err := db.Query(`SELECT ` + key + `, quote(post_type) FROM ` + table + ` ORDER BY 1`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var k, typ string
			if err := rows.Scan(&k, &typ); err != nil {
				t.Fatal(err)
			}
			got = append(got, k+"="+typ)
		}
		return fmt.Sprint(got)
	}
	const wantPosts = "[youtubeLive0000003-youtube='live' youtubeLong0000002-youtube='long_form' youtubeShrt0000001-youtube='short' youtubeUnkn0000004-youtube=NULL]"
	const wantListed = "[Live0000003='live' Long0000002='long_form' Shrt0000001='short' Unkn0000004=NULL]"

	t.Run("Shorts, long-form and live Posts are told apart, and an unknown type is NULL", func(t *testing.T) {
		data := t.TempDir()
		db, err := OpenRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		if _, err := Write(db, Change{Parts: listing}, at); err != nil {
			t.Fatal(err)
		}
		if got := types(t, db, "posts", "id"); got != wantPosts {
			t.Fatalf("posts %s, want %s", got, wantPosts)
		}
		if got := types(t, db, "listed_posts", "listed_key"); got != wantListed {
			t.Fatalf("listed_posts %s, want %s", got, wantListed)
		}
		if _, err := db.Exec(`INSERT INTO listed_posts (platform, listed_key, url, raw_path, recorded_at, post_type) VALUES ('youtube', 'x', 'https://youtu.be/x', 'p', 'now', 'reel')`); err == nil {
			t.Fatal("a post_type outside short, long_form and live was stored")
		}

		if _, err := WriteDump(db, data, false); err != nil {
			t.Fatal(err)
		}
		if _, err := Restore(data); err != nil {
			t.Fatal(err)
		}
		restored, err := Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = restored.Close() }()
		if got := types(t, restored, "posts", "id"); got != wantPosts {
			t.Fatalf("after restore, posts %s", got)
		}
	})

	t.Run("TypedListings names the listed keys that have a type", func(t *testing.T) {
		db, err := OpenRecord(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		if _, err := Write(db, Change{Parts: listing}, at); err != nil {
			t.Fatal(err)
		}
		typed, err := TypedListings(db, content.YouTube)
		if err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(typed) != "map[Live0000003:true Long0000002:true Shrt0000001:true]" {
			t.Fatalf("typed %v", typed)
		}
	})

	t.Run("a store made before post types gains them when opened", func(t *testing.T) {
		data := t.TempDir()
		old, err := openRW(filepath.Join(data, File))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := old.Exec(migrations[0].sql); err != nil {
			t.Fatal(err)
		}
		if _, err := old.Exec(`INSERT INTO schema_migrations (version, applied_at) VALUES (1, 'then'); PRAGMA user_version = 1`); err != nil {
			t.Fatal(err)
		}
		if err := old.Close(); err != nil {
			t.Fatal(err)
		}
		db, err := OpenRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		if _, err := Write(db, Change{Parts: listing}, at); err != nil {
			t.Fatal(err)
		}
		if got := types(t, db, "posts", "id"); got != wantPosts {
			t.Fatalf("posts %s, want %s", got, wantPosts)
		}
	})
}

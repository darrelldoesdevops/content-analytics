package store

import (
	"bytes"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func recordStore(t *testing.T) (string, *sql.DB) {
	t.Helper()
	data := dataWithSheet(t)
	if _, err := Rebuild(data); err != nil {
		t.Fatal(err)
	}
	db, err := OpenRecord(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return data, db
}

func manualRead(post content.PieceID, platform content.Platform, views float64, at time.Time, path, replaces string) raw.Read {
	var n content.Numbers
	n.Set("views", views)
	return raw.Read{Path: path, Post: post.Post(platform), ReadAt: at, AsOf: at, Kind: content.Poll, Source: content.Manual, EnteredAt: &at, Replaces: replaces, Numbers: n}
}

func TestRecord(t *testing.T) {
	at := time.Date(2026, 1, 7, 17, 30, 0, 0, content.Pacific)

	t.Run("the import keeps everything the archive holds", func(t *testing.T) {
		data := dataWithSheet(t)
		if _, err := raw.Register(data, "../../testdata/t01/pieces.json", "../../testdata/labels.yaml", now); err != nil {
			t.Fatal(err)
		}
		typo := manualRead("t01-A2", content.YouTube, 6400, at, "", "")
		enter(t, data, raw.Entry{Piece: "t01-A2", Platform: content.YouTube, ReadAt: at, Source: content.Manual, Numbers: typo.Numbers, URL: "https://example.com/youtube/a2-reup"}, at)
		archive, err := raw.Load(data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Rebuild(data); err != nil {
			t.Fatal(err)
		}
		db, err := OpenRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		stored, err := LoadSet(db)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range []struct{ what, a, b string }{
			{"posts", sprint(postsOf(archive.Posts)), sprint(postsOf(stored.Posts))},
			{"reads", sprint(readsOf(archive.Reads)), sprint(readsOf(stored.Reads))},
			{"labels", sprint(labelsOf(archive.Labels)), sprint(labelsOf(stored.Labels))},
		} {
			if c.a != c.b {
				t.Errorf("%s differ:\narchive %s\nstore   %s", c.what, c.a, c.b)
			}
		}
	})

	t.Run("reads refuse UPDATE and DELETE", func(t *testing.T) {
		_, db := recordStore(t)
		for _, stmt := range []string{
			`UPDATE raw_reads SET source = 'api'`,
			`DELETE FROM raw_reads`,
			`UPDATE raw_read_numbers SET value = 0`,
			`DELETE FROM raw_read_numbers`,
			`DELETE FROM sheet_posts`,
		} {
			if _, err := db.Exec(stmt); err == nil || !strings.Contains(err.Error(), "insert-only") {
				t.Errorf("%s: want insert-only refusal, got %v", stmt, err)
			}
		}
	})

	t.Run("a replacing read supersedes the one it names", func(t *testing.T) {
		_, db := recordStore(t)
		typo := manualRead("t01-A2", content.YouTube, 6400, at, "raw/manual/2026-01-07/a.json", "")
		if _, err := Write(db, Change{Parts: raw.Parts{Reads: []raw.Read{typo}}}, at); err != nil {
			t.Fatal(err)
		}
		fixed := manualRead("t01-A2", content.YouTube, 640, at, "raw/manual/2026-01-07/b.json", typo.Path)
		if _, err := Write(db, Change{Parts: raw.Parts{Reads: []raw.Read{fixed}}}, at.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		var v float64
		var path string
		if err := db.QueryRow(`SELECT value, raw_path FROM observations WHERE post_id = 't01-A2-youtube' AND check_in = '24h' AND metric = 'views'`).Scan(&v, &path); err != nil || v != 640 || path != fixed.Path {
			t.Fatalf("24h views %v from %s (%v), want 640 from the replacing read", v, path, err)
		}
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM raw_reads WHERE raw_path = ?`, typo.Path).Scan(&n); err != nil || n != 1 {
			t.Fatalf("the replaced read must stay in the record: %d %v", n, err)
		}
	})

	t.Run("a read nothing can place writes nothing", func(t *testing.T) {
		_, db := recordStore(t)
		bad := manualRead("t99-Z9", content.YouTube, 5, at, "raw/manual/2026-01-07/z.json", "")
		if _, err := Write(db, Change{Parts: raw.Parts{Reads: []raw.Read{bad}}}, at); err == nil {
			t.Fatal("a read of an unknown Post was written")
		}
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM raw_reads WHERE raw_path = ?`, bad.Path).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%d rows written (%v)", n, err)
		}
	})

	t.Run("an SQL fix shows after a recompute", func(t *testing.T) {
		_, db := recordStore(t)
		if _, err := db.Exec(`INSERT INTO raw_reads (post_id, kind, source, read_at, as_of, raw_path, recorded_at) VALUES ('t01-A2-youtube', 'poll', 'manual', '2026-01-08T01:30:00Z', '2026-01-08T01:30:00Z', 'sql: typed from Studio', '2026-01-09T00:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO raw_read_numbers (read_id, metric, value) VALUES (last_insert_rowid(), 'views', 777)`); err != nil {
			t.Fatal(err)
		}
		if _, err := Recompute(db); err != nil {
			t.Fatal(err)
		}
		var v float64
		if err := db.QueryRow(`SELECT value FROM observations WHERE post_id = 't01-A2-youtube' AND check_in = '24h' AND metric = 'views'`).Scan(&v); err != nil || v != 777 {
			t.Fatalf("24h views %v (%v), want 777", v, err)
		}
	})

	t.Run("store.sql is stable and restores the same store", func(t *testing.T) {
		data, db := recordStore(t)
		if _, err := Write(db, Change{Parts: raw.Parts{Reads: []raw.Read{manualRead("t01-A2", content.TikTok, 1250, at, "raw/manual/2026-01-07/c.json", "")}}}, at); err != nil {
			t.Fatal(err)
		}
		if _, err := WriteDump(db, data); err != nil {
			t.Fatal(err)
		}
		first, _ := os.ReadFile(filepath.Join(data, DumpFile))
		again, err := Dump(db)
		if err != nil || !bytes.Equal(first, again) {
			t.Fatalf("two dumps of one store differ (%v)", err)
		}
		before := observationRows(t, db)
		_ = db.Close()
		if err := os.Remove(filepath.Join(data, File)); err != nil {
			t.Fatal(err)
		}
		if _, err := Restore(data); err != nil {
			t.Fatal(err)
		}
		restored, err := OpenRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = restored.Close() }()
		if after := observationRows(t, restored); after != before {
			t.Fatalf("observations differ after restore:\n%s\nvs\n%s", before, after)
		}
		if redump, _ := Dump(restored); !bytes.Equal(first, redump) {
			t.Fatal("the restored store dumps differently")
		}
		if _, err := restored.Exec(`DELETE FROM raw_reads`); err == nil {
			t.Fatal("the restored store lost its insert-only triggers")
		}
	})

	t.Run("migrations run once and a file-built store is refused", func(t *testing.T) {
		data := t.TempDir()
		db, err := OpenRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		var v int
		if err := db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil || v != ContractVersion {
			t.Fatalf("user_version %d (%v)", v, err)
		}
		_ = db.Close()
		if db, err = OpenRecord(data); err != nil {
			t.Fatalf("reopening ran a migration again: %v", err)
		}
		_ = db.Close()

		old := t.TempDir()
		odb, err := openRW(filepath.Join(old, File))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := odb.Exec(`CREATE TABLE posts (id TEXT); PRAGMA user_version = 1;`); err != nil {
			t.Fatal(err)
		}
		_ = odb.Close()
		if _, err := OpenRecord(old); err != ErrFileBuilt {
			t.Fatalf("want ErrFileBuilt, got %v", err)
		}
	})
}

func sprint(v any) string { return fmt.Sprintf("%+v", v) }

func utc(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return t.UTC().Format(time.RFC3339Nano)
}

func postsOf(posts []content.Post) []string {
	var out []string
	for _, p := range posts {
		out = append(out, fmt.Sprintf("%s %s %s %s %s %s %s", p.ID, p.Piece, p.Batch, p.PieceName, p.URL, utc(p.Planned), utc(p.Published)))
	}
	return out
}

func labelsOf(labels []raw.PieceLabels) []string {
	var out []string
	for _, l := range labels {
		out = append(out, fmt.Sprintf("%s %s %s %v %s %v %s %s", l.Piece, l.Batch, l.Name, l.Labels, l.Tactic, l.Links, l.Path, utc(&l.RegisteredAt)))
	}
	return out
}

func readsOf(reads []raw.Read) []string {
	var out []string
	for _, r := range reads {
		line := fmt.Sprintf("%s %s %s %s %s %s %s", r.Path, r.Post, r.Kind, r.Source, r.ReadAt.UTC().Format(time.RFC3339Nano), r.AsOf.UTC().Format(time.RFC3339Nano), r.URL)
		for m, v := range r.Numbers.All() {
			line += fmt.Sprintf(" %s=%v", m, v)
		}
		out = append(out, line)
	}
	sort.Strings(out)
	return out
}

func observationRows(t *testing.T, db *sql.DB) string {
	t.Helper()
	rows, err := db.Query(`SELECT post_id, check_in, metric, status, COALESCE(value, ''), COALESCE(raw_path, '') FROM observations ORDER BY 1, 2, 3`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var b strings.Builder
	for rows.Next() {
		var a, c, m, s, v, p string
		if err := rows.Scan(&a, &c, &m, &s, &v, &p); err != nil {
			t.Fatal(err)
		}
		b.WriteString(strings.Join([]string{a, c, m, s, v, p}, "|") + "\n")
	}
	return b.String()
}

package main

import (
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"

	_ "modernc.org/sqlite"
)

func copyArchive(t *testing.T, from string) string {
	t.Helper()
	to := t.TempDir()
	if out, err := exec.Command("cp", "-R", filepath.Join(from, "raw"), to).CombinedOutput(); err != nil {
		t.Fatalf("cp: %v\n%s", err, out)
	}
	return to
}

func sqlExec(t *testing.T, data, stmt string) error {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(data, "store.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	_, err = db.Exec(stmt)
	return err
}

func TestRecord(t *testing.T) {
	day := time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)
	written := func(t *testing.T) string {
		t.Helper()
		data := t.TempDir()
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		mustCa(t, day, "register", "../../testdata/t01", "--labels", "../../testdata/labels.yaml", "--data", data)
		mustCa(t, day, "read", "t01-A2", "youtube", "--views", "640", "--at", "2026-01-07 17:30", "--url", "https://example.com/youtube/a2-reup", "--data", data)
		return data
	}

	t.Run("the one-time import of data/raw/ shows the same", func(t *testing.T) {
		data := written(t)
		before := mustCa(t, day, "show", "t01", "--data", data)
		imported := copyArchive(t, data)
		out := mustCa(t, day, "rebuild", "--data", imported)
		if !strings.Contains(out, "imported "+imported+"/raw/ into the store: 7 posts") {
			t.Fatalf("rebuild said:\n%s", out)
		}
		if after := mustCa(t, day, "show", "t01", "--data", imported); after != before {
			t.Fatalf("ca show differs after the import:\nbefore\n%s\nafter\n%s", before, after)
		}
		if _, err := os.Stat(filepath.Join(imported, "store.sql")); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("rebuild refuses a store that already holds the record", func(t *testing.T) {
		data := written(t)
		if _, err := ca(t, day, "rebuild", "--data", data); err == nil || !strings.Contains(err.Error(), "ca restore") {
			t.Fatalf("want a refusal naming ca restore, got %v", err)
		}
		mustCa(t, day, "rebuild", "--force", "--data", data)
	})

	t.Run("reads refuse UPDATE and an SQL fix shows after ca recompute", func(t *testing.T) {
		data := written(t)
		if err := sqlExec(t, data, `UPDATE raw_read_numbers SET value = 1`); err == nil || !strings.Contains(err.Error(), "insert-only") {
			t.Fatalf("want an insert-only refusal, got %v", err)
		}
		if err := sqlExec(t, data, `INSERT INTO raw_reads (post_id, kind, source, read_at, as_of, replaces_id, raw_path, recorded_at)
			SELECT post_id, kind, source, read_at, as_of, id, 'sql: 640 was 604', '2026-01-20T17:00:00Z' FROM raw_reads WHERE raw_path LIKE 'raw/manual/%';
			INSERT INTO raw_read_numbers (read_id, metric, value) VALUES (last_insert_rowid(), 'views', 604);`); err != nil {
			t.Fatal(err)
		}
		mustCa(t, day, "recompute", "--data", data)
		lineWith(t, mustCa(t, day, "show", "t01-A2-youtube", "--data", data), "24h", "views", "604")
	})

	t.Run("every writer refuses a missing store.sqlite instead of pushing an empty store", func(t *testing.T) {
		bare, data := dataClone(t)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		committed := gitOut(t, bare, "show", "main:store.sql")
		if err := os.Rename(filepath.Join(data, "store.sqlite"), filepath.Join(t.TempDir(), "moved.sqlite")); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{
			{"pass", "--fake", fakeDir},
			{"read", "t01-A2", "youtube", "--views", "640", "--at", "2026-01-07 17:30"},
			{"register", "../../testdata/t01", "--labels", "../../testdata/labels.yaml"},
			{"import-sheet", "../../testdata/t02-sheet.csv", "--batch", "t02"},
			{"recompute"},
		} {
			if _, err := ca(t, day, append(args, "--data", data)...); err == nil || !strings.Contains(err.Error(), "ca restore") {
				t.Errorf("ca %s: want a refusal naming ca restore, got %v", args[0], err)
			}
		}
		if _, err := os.Stat(filepath.Join(data, "store.sqlite")); !os.IsNotExist(err) {
			t.Fatalf("a refused writer made a store: %v", err)
		}
		if got := gitOut(t, bare, "show", "main:store.sql"); got != committed {
			t.Fatal("the pushed store.sql changed")
		}
		mustCa(t, day, "restore", "--data", data)
		mustCa(t, day, "read", "t01-A2", "youtube", "--views", "640", "--at", "2026-01-07 17:30", "--data", data)
	})

	t.Run("recompute commits and pushes store.sql", func(t *testing.T) {
		bare, data := dataClone(t)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		if err := sqlExec(t, data, `INSERT INTO calls (made_on, batch, check_in, worked, recorded_at) VALUES ('2026-01-20', 't01', '7d', 'the hook', '2026-01-20T17:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		out := mustCa(t, day, "recompute", "--data", data)
		if !strings.Contains(out, `committed and pushed "recompute 2026-01-20 09:00"`) || !strings.Contains(gitOut(t, bare, "show", "main:store.sql"), "the hook") {
			t.Fatalf("recompute said:\n%s", out)
		}
	})

	t.Run("restore makes the same store from store.sql", func(t *testing.T) {
		data := written(t)
		before := mustCa(t, day, "show", "t01", "--data", data)
		if err := os.Remove(filepath.Join(data, "store.sqlite")); err != nil {
			t.Fatal(err)
		}
		out := mustCa(t, day, "restore", "--data", data)
		if !strings.Contains(out, "restored store.sqlite from store.sql") {
			t.Fatalf("restore said:\n%s", out)
		}
		if after := mustCa(t, day, "show", "t01", "--data", data); after != before {
			t.Fatalf("ca show differs after restore:\nbefore\n%s\nafter\n%s", before, after)
		}
	})

	t.Run("restore refuses to drop rows store.sql lacks", func(t *testing.T) {
		data := written(t)
		if err := sqlExec(t, data, `INSERT INTO calls (made_on, batch, check_in, worked, recorded_at) VALUES ('2026-01-20', 't01', '7d', 'the hook', '2026-01-20T17:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		if _, err := ca(t, day, "restore", "--data", data); err == nil || !strings.Contains(err.Error(), "--force") {
			t.Fatalf("want a refusal, got %v", err)
		}
		mustCa(t, day, "restore", "--force", "--data", data)
	})
}

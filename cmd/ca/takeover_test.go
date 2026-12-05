package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func storeRows(t *testing.T, data, query string) string {
	t.Helper()
	var out sql.NullString
	if err := openStore(t, data).QueryRow(`SELECT group_concat(r, ' ') FROM (` + query + `)`).Scan(&out); err != nil {
		t.Fatal(err)
	}
	return out.String
}

func TestRegisterTakesOverHistory(t *testing.T) {
	day := time.Date(2026, 1, 20, 10, 0, 0, 0, content.Pacific)
	data := t.TempDir()
	mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
	mustCa(t, day, "import-sheet", "../../testdata/h01-sheet.csv", "--batch", "h01", "--data", data)
	const baselines = `SELECT post_id || ':' || check_in || ':' || metric || ':' || COALESCE(baseline, '-') || ':' || baseline_posts AS r FROM multiples ORDER BY post_id, check_in, metric`
	before := storeRows(t, data, baselines)
	if before == "" {
		t.Fatal("the made-up data has no Baselines to compare")
	}

	out := mustCa(t, day, "register", "../../testdata/t11", "--data", data)
	lineWith(t, out, "t11-K1-tiktok", "takes", "over", "h01-v1-tiktok,", "history", "Batch's", "Post,")
	if n := strings.Count(out, "takes over"); n != 1 {
		t.Fatalf("register reported %d takeovers:\n%s", n, out)
	}
	lineWith(t, out, "note:", "t11-K2-tiktok", "shares", "its", "link", "with", "t01-A1-tiktok,")
	if n := strings.Count(out, "note:"); n != 1 {
		t.Fatalf("register gave %d notes:\n%s", n, out)
	}

	t.Run("one Post per link, with the history Post's publish time and reads", func(t *testing.T) {
		if got := storeRows(t, data, `SELECT id || '=' || COALESCE(published_at, '-') AS r FROM posts WHERE url LIKE '%tiktok/h1%' ORDER BY id`); got != "t11-K1-tiktok=2025-12-02T01:00:00Z" {
			t.Fatalf("Posts with h1's link: %s", got)
		}
		if got := storeRows(t, data, `SELECT post_id || ':' || metric || '=' || value AS r FROM numbers WHERE post_id IN ('t11-K1-tiktok', 'h01-v1-tiktok') ORDER BY metric`); got != "t11-K1-tiktok:likes=200 t11-K1-tiktok:views=5000" {
			t.Fatalf("lifetime numbers: %s", got)
		}
		if got := storeRows(t, data, `SELECT id AS r FROM posts WHERE piece_id LIKE 'h01-%'`); got != "h01-v2-tiktok" {
			t.Fatalf("h01 keeps %s", got)
		}
	})

	t.Run("lifetime reads stay out of Observations and Baselines", func(t *testing.T) {
		if got := storeRows(t, data, `SELECT check_in || ':' || metric AS r FROM observations WHERE post_id = 't11-K1-tiktok' AND value IS NOT NULL`); got != "" {
			t.Fatalf("Observations from lifetime reads: %s", got)
		}
		if after := storeRows(t, data, baselines); after != before {
			t.Fatalf("Baselines changed:\nbefore %s\nafter  %s", before, after)
		}
	})

	t.Run("a release Batch's Post is not taken over", func(t *testing.T) {
		if got := storeRows(t, data, `SELECT DISTINCT post_id AS r FROM numbers WHERE post_id IN ('t01-A1-tiktok', 't11-K2-tiktok')`); got != "t01-A1-tiktok" {
			t.Fatalf("A1's TikTok reads are on %s", got)
		}
	})

	t.Run("a Batch with no shared link gets no note", func(t *testing.T) {
		if out := mustCa(t, day, "register", "../../testdata/t01", "--data", data); strings.Contains(out, "note:") {
			t.Fatalf("register t01 said:\n%s", out)
		}
	})

	t.Run("a later register reports only its own takeovers", func(t *testing.T) {
		dir := writePieces(t, "t12", `{"batch": "t12", "pieces": [{"name": "K3", "posts": {"tiktok": "https://example.com/tiktok/h2"}}]}`)
		out := mustCa(t, day.Add(time.Minute), "register", dir, "--labels", "../../testdata/labels.yaml", "--data", data)
		lineWith(t, out, "t12-K3-tiktok", "takes", "over", "h01-v2-tiktok,")
		if n := strings.Count(out, "takes over"); n != 1 {
			t.Fatalf("register reported %d takeovers:\n%s", n, out)
		}
	})
}

func writePieces(t *testing.T, batch, body string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), batch)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pieces.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestTakenOverReads(t *testing.T) {
	day := time.Date(2026, 1, 20, 10, 0, 0, 0, content.Pacific)
	historyData := func(t *testing.T) string {
		data := t.TempDir()
		mustCa(t, day, "import-sheet", "../../testdata/h01-sheet.csv", "--batch", "h01", "--data", data)
		return data
	}
	views := `SELECT value AS r FROM numbers WHERE post_id = 't11-K1-tiktok' AND metric = 'views' ORDER BY value`

	t.Run("a typed read that moved with a takeover can be corrected on its new Post", func(t *testing.T) {
		data := historyData(t)
		out := mustCa(t, day, "read", "h01-v1", "tiktok", "--views", "47000", "--at", "2026-01-20 09:30", "--data", data)
		typo := strings.Fields(strings.TrimPrefix(lineWith(t, out, "wrote"), "wrote "))[0]
		mustCa(t, day.Add(time.Minute), "register", "../../testdata/t11", "--data", data)
		mustCa(t, day.Add(2*time.Minute), "read", "t11-K1", "tiktok", "--views", "48000", "--at", "2026-01-20 09:30", "--replaces", typo, "--data", data)
		if got := storeRows(t, data, views); got != "5000 48000" {
			t.Fatalf("t11-K1-tiktok views %s", got)
		}
		mustCa(t, day.Add(3*time.Minute), "rebuild", "--force", "--no-push", "--data", data)
		if got := storeRows(t, data, views); got != "5000 48000" {
			t.Fatalf("after rebuild, t11-K1-tiktok views %s", got)
		}
	})

	t.Run("a read still cannot replace one of a Post nothing moved", func(t *testing.T) {
		data := historyData(t)
		out := mustCa(t, day, "read", "h01-v2", "tiktok", "--views", "47000", "--at", "2026-01-20 09:30", "--data", data)
		typo := strings.Fields(strings.TrimPrefix(lineWith(t, out, "wrote"), "wrote "))[0]
		mustCa(t, day.Add(time.Minute), "register", "../../testdata/t11", "--data", data)
		if _, err := ca(t, day.Add(2*time.Minute), "read", "t11-K1", "tiktok", "--views", "48000", "--replaces", typo, "--data", data); err == nil || !strings.Contains(err.Error(), "is a read of h01-v2-tiktok, not t11-K1-tiktok") {
			t.Fatalf("replaced h01-v2's read from t11-K1: %v", err)
		}
	})

	t.Run("a second Piece with a taken-over link gets a note, and the takeover stops", func(t *testing.T) {
		data := historyData(t)
		mustCa(t, day, "register", "../../testdata/t11", "--data", data)
		dir := writePieces(t, "t13", `{"batch": "t13", "pieces": [{"name": "K9", "posts": {"tiktok": "https://example.com/tiktok/h1"}}]}`)
		out := mustCa(t, day.Add(time.Minute), "register", dir, "--labels", "../../testdata/labels.yaml", "--data", data)
		lineWith(t, out, "note:", "t13-K9-tiktok", "shares", "with", "h01-v1-tiktok,")
		lineWith(t, out, "note:", "t13-K9-tiktok", "shares", "with", "t11-K1-tiktok,")
		if n := strings.Count(out, "note:"); n != 2 || strings.Contains(out, "takes over") {
			t.Fatalf("register said:\n%s", out)
		}
	})
}

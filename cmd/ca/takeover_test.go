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

	t.Run("a later register reports only its own takeovers", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "t12")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "pieces.json"), []byte(`{"batch": "t12", "pieces": [{"name": "K3", "posts": {"tiktok": "https://example.com/tiktok/h2"}}]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		out := mustCa(t, day.Add(time.Minute), "register", dir, "--labels", "../../testdata/labels.yaml", "--data", data)
		lineWith(t, out, "t12-K3-tiktok", "takes", "over", "h01-v2-tiktok,")
		if n := strings.Count(out, "takes over"); n != 1 {
			t.Fatalf("register reported %d takeovers:\n%s", n, out)
		}
	})
}

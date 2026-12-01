package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestReadURL(t *testing.T) {
	t.Run("a re-upload's link replaces the shown one", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "read", "A2", "tiktok", "--views", "40", "--url", "https://example.com/tiktok/a2-reup", "--data", data)
		first := strings.Fields(strings.TrimPrefix(lineWith(t, out, "wrote"), "wrote "))[0]
		lineWith(t, out, "t01-A2-tiktok", "https://example.com/tiktok/a2-reup", "published")

		mustCa(t, day.Add(time.Minute), "read", "A2", "tiktok", "--views", "50", "--url", "https://example.com/tiktok/a2-again", "--data", data)
		out = mustCa(t, day.Add(time.Minute), "show", "t01-A2-tiktok", "--data", data)
		lineWith(t, out, "t01-A2-tiktok", "https://example.com/tiktok/a2-again", "published")

		b, err := os.ReadFile(filepath.Join(data, first))
		if err != nil || !strings.Contains(string(b), "https://example.com/tiktok/a2-reup") {
			t.Fatalf("the earlier link must stay in its Raw read: %v\n%s", err, b)
		}
	})

	t.Run("a correction keeps the link", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "read", "A2", "tiktok", "--views", "12340", "--at", "2026-01-07 17:10", "--url", "https://example.com/tiktok/a2-reup", "--data", data)
		typo := strings.Fields(strings.TrimPrefix(lineWith(t, out, "wrote"), "wrote "))[0]
		out = mustCa(t, day.Add(time.Minute), "read", "A2", "tiktok", "--views", "1234", "--at", "2026-01-07 17:10", "--replaces", typo, "--data", data)
		lineWith(t, out, "t01-A2-tiktok", "https://example.com/tiktok/a2-reup", "published")
	})

	t.Run("refuses a bad link", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		if out, err := ca(t, day, "read", "A2", "tiktok", "--views", "5", "--url", "example.com/a2", "--data", data); err == nil {
			t.Fatalf("a link without a scheme was accepted:\n%s", out)
		}
	})
}

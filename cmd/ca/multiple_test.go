package main

import (
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestShowMultiples(t *testing.T) {
	data := t.TempDir()
	day := time.Date(2026, 4, 20, 9, 0, 0, 0, content.Pacific)
	mustCa(t, day, "import-sheet", "../../testdata/t02-sheet.csv", "--batch", "t02", "--data", data)
	mustCa(t, day, "import-sheet", "../../testdata/t03-sheet.csv", "--batch", "t03", "--data", data)

	t.Run("a batch prints each read number's multiple", func(t *testing.T) {
		out := mustCa(t, day, "show", "t03", "--data", data)
		q1 := section(t, out, "t03-Q1-tiktok")
		lineWith(t, q1, "7d", "views", "5100", "2550", "(30", "posts)", "2.0×")
		lineWith(t, q1, "7d", "comments", "30", "10", "(20", "posts)", "3.0×")
		lineWith(t, q1, "7d", "likes", "40", "0", "(30", "posts)", "no", "baseline", "yet")
		lineWith(t, q1, "7d", "follows_per_view", "1%", "1%", "(30", "posts)", "1.0×")
		lineWith(t, section(t, out, "t03-Q1-youtube"), "7d", "views", "800", "—", "no", "baseline", "yet")
		lineWith(t, section(t, out, "t03-Q3-tiktok"), "(nothing", "read", "yet)")
		if strings.Contains(out, "READ AT") {
			t.Fatal("a whole batch should not print the read detail")
		}
	})

	t.Run("a post prints its multiples after its reads", func(t *testing.T) {
		out := mustCa(t, day, "show", "t02-P40-tiktok", "--data", data)
		lineWith(t, out, "7d", "views", "4000", "3825", "(2", "posts)", "no", "baseline", "yet")
		if !strings.Contains(out, "READ AT") {
			t.Fatalf("a single post keeps its read detail:\n%s", out)
		}
	})
}

func section(t *testing.T, out, post string) string {
	t.Helper()
	_, rest, ok := strings.Cut(out, "\n"+post+" multiples\n")
	if !ok {
		t.Fatalf("no section for %s in:\n%s", post, out)
	}
	if i := strings.Index(rest, "\n\n"); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

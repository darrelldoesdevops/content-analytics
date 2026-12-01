package main

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func ca(t *testing.T, now time.Time, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(args, &out, func() time.Time { return now })
	return out.String(), err
}

func mustCa(t *testing.T, now time.Time, args ...string) string {
	t.Helper()
	out, err := ca(t, now, args...)
	if err != nil {
		t.Fatalf("ca %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return out
}

func lineWith(t *testing.T, out string, parts ...string) string {
	t.Helper()
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		match := true
		for _, p := range parts {
			if !strings.Contains(" "+strings.Join(fields, " ")+" ", " "+p+" ") {
				match = false
				break
			}
		}
		if match {
			return line
		}
	}
	t.Fatalf("no line with %q in:\n%s", parts, out)
	return ""
}

func TestImportSheet(t *testing.T) {
	t.Run("copies the sheet and rebuilds", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)
		out := mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		if !strings.Contains(out, "copied raw/sheet/2026-01-07/t01-172000.csv") || !strings.Contains(out, "6 posts, 17 numbers") {
			t.Fatalf("import said:\n%s", out)
		}
	})
}

func TestRead(t *testing.T) {
	t.Run("writes a raw read and shows the post", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "read", "t01-A2", "tiktok", "--views", "1,250", "--likes", "60", "--at", "2026-01-07 17:05", "--data", data)
		if !strings.Contains(out, "wrote raw/manual/2026-01-07/") {
			t.Fatalf("read said:\n%s", out)
		}
		lineWith(t, out, "t01-A2-tiktok", "24h", "Wed", "Jan", "7", "17:04", "read", "1250", "24.0h", "1/1")
		lineWith(t, out, "24h", "views", "1250", "24.0h", "poll", "manual")
		lineWith(t, out, "t01-A2-tiktok", "https://example.com/tiktok/a2", "published", "Tue", "Jan", "6", "17:04", "PST")
	})

	t.Run("a read past the limit gives no replaces hint", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 10, 9, 0, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		mustCa(t, day, "read", "A2", "tiktok", "--views", "1250", "--at", "2026-01-07 17:30", "--data", data)
		out := mustCa(t, day, "read", "A2", "tiktok", "--views", "3100", "--at", "2026-01-08 17:04", "--data", data)
		if !strings.Contains(out, "24h views stays 1250") {
			t.Fatalf("a second read exactly at the 48h limit should point to --replaces:\n%s", out)
		}
		out = mustCa(t, day.Add(time.Minute), "read", "A2", "tiktok", "--views", "3101", "--at", "2026-01-08T17:04:01-08:00", "--data", data)
		if strings.Contains(out, "24h views stays") {
			t.Fatalf("a read one second past the 48h limit could never serve 24h, so it is no typo of it:\n%s", out)
		}
		lineWith(t, out, "t01-A2-tiktok", "24h", "read", "1250", "24.4h", "1/1")
	})

	t.Run("enters a daily bucket", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "read", "t01-A1", "youtube", "--shares", "9", "--through", "2026-01-12", "--source", "studio_export", "--data", data)
		lineWith(t, out, "7d", "shares", "9", "175.0h", "daily", "studio_export")
	})

	t.Run("warns when taken just before a check-in", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "read", "t01-A2", "youtube", "--views", "700", "--at", "2026-01-07 16:55", "--data", data)
		if !strings.Contains(out, "is 5m before the 24h Check-in") {
			t.Fatalf("no warning:\n%s", out)
		}
		lineWith(t, out, "t01-A2-youtube", "24h", "due", "—")
	})

	t.Run("refuses mistakes", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		for _, c := range []struct {
			name string
			args []string
		}{
			{"unknown piece", []string{"read", "t01-A9", "tiktok", "--views", "5"}},
			{"unknown platform", []string{"read", "t01-A1", "myspace", "--views", "5"}},
			{"no numbers", []string{"read", "t01-A1", "tiktok"}},
			{"not a number", []string{"read", "t01-A1", "tiktok", "--views", "lots"}},
			{"future read time", []string{"read", "t01-A1", "tiktok", "--views", "5", "--at", "2026-01-09 17:00"}},
			{"unknown metric", []string{"read", "t01-A1", "tiktok", "--viewz", "5"}},
			{"nan", []string{"read", "t01-A1", "tiktok", "--views", "NaN"}},
			{"fractional count", []string{"read", "t01-A1", "tiktok", "--views", "12.5"}},
			{"read before publish", []string{"read", "t01-A1", "tiktok", "--views", "5", "--at", "2025-01-07 17:00"}},
			{"replaces a missing read", []string{"read", "t01-A1", "tiktok", "--views", "5", "--replaces", "raw/manual/2026-01-07/nothing.json"}},
			{"replaces a sheet", []string{"read", "t01-A1", "tiktok", "--views", "5", "--replaces", "raw/sheet/2026-01-07/t01-172000.csv"}},
		} {
			t.Run(c.name, func(t *testing.T) {
				if out, err := ca(t, day, append(c.args, "--data", data)...); err == nil {
					t.Errorf("ca %s was accepted:\n%s", strings.Join(c.args, " "), out)
				}
			})
		}
	})

	t.Run("retyping a number points to replaces", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "read", "t01-A2", "youtube", "--views", "12340", "--at", "2026-01-07 17:10", "--data", data)
		typo := strings.Fields(strings.TrimPrefix(lineWith(t, out, "wrote"), "wrote "))[0]

		out = mustCa(t, day.Add(2*time.Minute), "read", "t01-A2", "youtube", "--views", "1234", "--data", data)
		if !strings.Contains(out, "24h views stays 12340 from the earlier "+typo+"; if that was a typo, enter the number again with --replaces "+typo) {
			t.Fatalf("no hint to replace:\n%s", out)
		}

		out = mustCa(t, day.Add(3*time.Minute), "read", "a2", "youtube", "--views", "1234", "--at", "2026-01-07 17:10", "--replaces", typo, "--data", data)
		lineWith(t, out, "t01-A2-youtube", "24h", "read", "1234")
	})

	t.Run("a correction keeps the publish time it replaces", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "read", "A2", "youtube", "--views", "12340", "--at", "2026-01-07 17:10", "--published-at", "2026-01-06 17:04", "--data", data)
		typo := strings.Fields(strings.TrimPrefix(lineWith(t, out, "wrote"), "wrote "))[0]
		mustCa(t, day.Add(time.Minute), "read", "A2", "youtube", "--views", "1234", "--at", "2026-01-07 17:10", "--replaces", typo, "--data", data)
		out = mustCa(t, day.Add(time.Minute), "show", "a2", "--data", data)
		lineWith(t, out, "t01-A2-youtube", "https://example.com/youtube/a2", "published", "17:04")
	})

	t.Run("help lists every number", func(t *testing.T) {
		_, err := ca(t, time.Now(), "read", "-h")
		if err == nil || !strings.Contains(err.Error(), "--stayed-to-watch-percent") || !strings.Contains(err.Error(), "--profile-visits-attributed") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("an unquoted time gets a hint", func(t *testing.T) {
		_, err := ca(t, time.Now(), "read", "t01-A1", "tiktok", "--views", "5", "--at", "2026-01-07", "17:05", "--data", t.TempDir())
		if err == nil || !strings.Contains(err.Error(), "quote a time") {
			t.Fatalf("got %v", err)
		}
	})
}

func TestShow(t *testing.T) {
	t.Run("a batch prints only the summary", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		mustCa(t, day, "read", "t01-A2", "tiktok", "--views", "1,250", "--likes", "60", "--at", "2026-01-07 17:05", "--data", data)
		out := mustCa(t, day, "show", "t01", "--data", data)
		lineWith(t, out, "t01-A1-youtube", "24h", "past", "limit", "—", "—", "0/1")
		lineWith(t, out, "t01-A2-youtube", "24h", "due", "—")
		lineWith(t, out, "t01-A1-tiktok", "7d", "partial", "9000", "168.5h", "8/11")
		lineWith(t, out, "t01-A2-instagram", "28d", "upcoming")
		if strings.Contains(out, "READ AT") {
			t.Fatal("a whole batch should print only the summary")
		}
	})

	t.Run("says past limit only once the limit passes", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		limit := time.Date(2026, 1, 8, 17, 0, 0, 0, content.Pacific)
		lineWith(t, mustCa(t, limit, "show", "t01-A2-youtube", "--data", data), "t01-A2-youtube", "24h", "due", "—", "—", "0/1")
		lineWith(t, mustCa(t, limit.Add(time.Minute), "show", "t01-A2-youtube", "--data", data), "t01-A2-youtube", "24h", "past", "limit", "—", "—", "0/1")
	})

	t.Run("needs a store", func(t *testing.T) {
		if _, err := ca(t, time.Now(), "show", "--data", t.TempDir()); err == nil || !strings.Contains(err.Error(), "ca rebuild") {
			t.Fatalf("got %v", err)
		}
	})
}

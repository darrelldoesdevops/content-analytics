package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/tiktok/studiofake"
)

const tiktokDir = "../../testdata/tiktok/studio"

func TestTikTokPass(t *testing.T) {
	day := time.Date(2026, 1, 13, 18, 0, 0, 0, content.Pacific)
	_, data := dataClone(t)
	out := mustCa(t, day, "pass", "--tiktok-fake", tiktokDir, "--no-push", "--data", data)
	for _, want := range []string{
		"tiktok: listed 8 Posts, 8 new (tiktok7440000000000000000-tiktok, ",
		"tiktok7450000000000000004-tiktok); 3 Check-ins due; 5 Raw reads; 2 archived responses; 33 notes in run_records: sent keys cursor,query,size; 33 items, has_more true (1), sent keys cursor,query,size; 5 items, has_more false (1), sent keys cursor,query,size; 0 items, has_more false (1), not published yet (post_time after this read) (29), in review (1)",
		"tiktokexport: listed 0 Posts; 0 Check-ins due; 0 Raw reads; 1 archived responses",
		`committed "pass 2026-01-13"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("pass did not say %q:\n%s", want, out)
		}
	}
	files := gitOut(t, data, "show", "--name-only", "--format=", "HEAD")
	for _, want := range []string{"raw/tiktok/2026-01-13/180000-list.json", "raw/tiktok/2026-01-13/180000-insight.json", "raw/tiktokexport/2026-01-13/180000-studio.zip", "store.sql"} {
		if !strings.Contains(files, want) {
			t.Errorf("the pass commit lacks %s:\n%s", want, files)
		}
	}

	t.Run("no cookie value or auth header in the output or anything committed", func(t *testing.T) {
		blob := out + gitOut(t, data, "log", "-p", "--all", "--text")
		_ = filepath.WalkDir(data, func(path string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				b, _ := os.ReadFile(path)
				blob += string(b)
			}
			return nil
		})
		for _, secret := range []string{studiofake.SessionValue, studiofake.TokenValue, studiofake.TokenHeader} {
			if strings.Contains(blob, secret) {
				t.Errorf("%q leaked", secret)
			}
		}
	})

	t.Run("the next week's pass skips the ZIP until 7 days have passed", func(t *testing.T) {
		out := mustCa(t, day.AddDate(0, 0, 6), "pass", "--tiktok-fake", tiktokDir, "--no-push", "--data", data)
		lineWith(t, out, "tiktokexport:", "0", "archived", "responses")
		out = mustCa(t, day.AddDate(0, 0, 7), "pass", "--tiktok-fake", tiktokDir, "--no-push", "--data", data)
		lineWith(t, out, "tiktokexport:", "1", "archived", "responses")
	})

	t.Run("an expired login skips TikTok; the ZIP, not due this week, is not tried", func(t *testing.T) {
		out := mustCa(t, day.AddDate(0, 0, 8), "pass", "--tiktok-fake", "../../testdata/tiktok/logged-out", "--no-push", "--data", data)
		for _, want := range []string{
			"tiktok: skipped: log in to TikTok again (Studio sent the browser to its login page); last read 2026-01-20, 1 day(s) unread",
			"tiktokexport: listed 0 Posts; 0 Check-ins due; 0 Raw reads; 0 archived responses",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("want %q:\n%s", want, out)
			}
		}
	})

	t.Run("rebuild reads the archived TikTok responses back", func(t *testing.T) {
		before := mustCa(t, day, "show", "tiktok7450000000000000001-tiktok", "--data", data)
		mustCa(t, day, "rebuild", "--force", "--no-push", "--data", data)
		if after := mustCa(t, day, "show", "tiktok7450000000000000001-tiktok", "--data", data); after != before {
			t.Fatalf("show changed across rebuild:\n%s\n---\n%s", before, after)
		}
	})
}

func TestLoginArgs(t *testing.T) {
	data := filepath.Join(t.TempDir(), "data")
	if _, err := ca(t, time.Now(), "login", "instagram", "--data", data); err == nil || !strings.Contains(err.Error(), "ca login takes tiktok") {
		t.Fatalf("ca login instagram: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(data), ".chrome-profile")); !os.IsNotExist(err) {
		t.Fatalf("a refused login made the profile: %v", err)
	}
}

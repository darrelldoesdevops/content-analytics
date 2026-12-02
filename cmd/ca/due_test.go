package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
)

func dueData(t *testing.T) (string, time.Time) {
	t.Helper()
	data := t.TempDir()
	now := time.Date(2026, 1, 13, 9, 0, 0, 0, content.Pacific)
	mustCa(t, now, "import-sheet", "../../testdata/due-sheet.csv", "--batch", "d01", "--data", data)
	return data, now
}

func TestDueBrowser(t *testing.T) {
	t.Run("lists due browser reads, most urgent first", func(t *testing.T) {
		data, now := dueData(t)
		out := mustCa(t, now, "due", "--browser", "--data", data)
		for _, want := range []string{
			"4 browser reads due at Tue Jan 13 09:00 PT",
			"d01-D5 tiktok 24h",
			"open      https://www.tiktok.com/tiktokstudio/analytics/7000000000000000005",
			"published planned for Sun Jan 11 17:00 PT, not confirmed",
			"limit     Tue Jan 13 17:00 PT",
			"record    ca read d01-D5 tiktok --views N --published-at TIME",
			"d01-D1 tiktok 7d",
			"numbers   views accounts_reached likes comments shares saves profile_visits_attributed follows_attributed average_watch_seconds completion_percent",
			"--completion-percent N --published-at 2026-01-05T17:02:00-08:00",
			"d01-D2 tiktok 7d",
			"record    ca read d01-D2 tiktok --accounts-reached N --likes N",
			"d01-D1 instagram 7d",
			"open      https://www.instagram.com/reel/EXAMPLED1/",
			"numbers   profile_visits_attributed follows_attributed average_watch_seconds",
			"record    ca read d01-D1 instagram --profile-visits-attributed N --follows-attributed N --average-watch-seconds N --published-at 2026-01-05T17:03:00-08:00",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in:\n%s", want, out)
			}
		}
		if i, j, k := strings.Index(out, "d01-D5 tiktok"), strings.Index(out, "d01-D1 tiktok"), strings.Index(out, "d01-D1 instagram"); i > j || j > k {
			t.Errorf("want D5 (limit Jan 13), then D1 tiktok, then D1 instagram (limits Jan 14 17:02, 17:03):\n%s", out)
		}
	})

	t.Run("leaves out not due, past limit and numbers already read", func(t *testing.T) {
		data, now := dueData(t)
		out := mustCa(t, now, "due", "--browser", "--data", data)
		for _, post := range []string{"d01-D2 tiktok --views", "d01-D3", "d01-D4", "d01-D1 tiktok 24h"} {
			if strings.Contains(out, post) {
				t.Errorf("%s should not be due:\n%s", post, out)
			}
		}
	})

	t.Run("a recorded read is no longer due", func(t *testing.T) {
		data, now := dueData(t)
		mustCa(t, now, "read", "d01-D5", "tiktok", "--views", "700", "--published-at", "2026-01-11 17:05", "--data", data)
		out := mustCa(t, now, "due", "--browser", "--data", data)
		if strings.Contains(out, "d01-D5") || !strings.Contains(out, "3 browser reads due") {
			t.Fatalf("D5 was read:\n%s", out)
		}
	})

	t.Run("json gives the same and never writes", func(t *testing.T) {
		data, now := dueData(t)
		before, err := os.ReadFile(filepath.Join(data, "store.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		out := mustCa(t, now, "due", "--browser", "--json", "--data", data)
		var got []struct {
			Piece       string   `json:"piece"`
			Platform    string   `json:"platform"`
			CheckIn     string   `json:"check_in"`
			Link        string   `json:"link"`
			PublishedAt string   `json:"published_at"`
			Limit       string   `json:"limit"`
			Numbers     []string `json:"numbers"`
			Command     string   `json:"command"`
		}
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("%v:\n%s", err, out)
		}
		if len(got) != 4 {
			t.Fatalf("want 4 reads:\n%s", out)
		}
		ig := got[3]
		if ig.Piece != "d01-D1" || ig.Platform != "instagram" || ig.CheckIn != "7d" || ig.Link != "https://www.instagram.com/reel/EXAMPLED1/" ||
			ig.PublishedAt != "2026-01-05T17:03:00-08:00" || ig.Limit != "2026-01-14T17:03:00-08:00" ||
			strings.Join(ig.Numbers, " ") != "profile_visits_attributed follows_attributed average_watch_seconds" || !strings.HasPrefix(ig.Command, "ca read d01-D1 instagram ") {
			t.Fatalf("instagram read = %+v", ig)
		}
		if got[0].PublishedAt != "" {
			t.Fatalf("a planned time is not a publish time: %+v", got[0])
		}
		after, err := os.ReadFile(filepath.Join(data, "store.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(before, after) {
			t.Fatal("ca due changed store.sqlite")
		}
	})

	t.Run("nothing due says so", func(t *testing.T) {
		data, _ := dueData(t)
		out := mustCa(t, time.Date(2026, 3, 1, 9, 0, 0, 0, content.Pacific), "due", "--browser", "--data", data)
		if !strings.Contains(out, "no browser reads due at Sun Mar 1 09:00 PT") {
			t.Fatalf("got:\n%s", out)
		}
		out = mustCa(t, time.Date(2026, 3, 1, 9, 0, 0, 0, content.Pacific), "due", "--browser", "--json", "--data", data)
		if strings.TrimSpace(out) != "[]" {
			t.Fatalf("got:\n%s", out)
		}
	})

	t.Run("a TikTok link without a video id is opened as it is", func(t *testing.T) {
		published := time.Date(2026, 1, 11, 17, 0, 0, 0, content.Pacific)
		post := content.Post{ID: "d01-D6-tiktok", Piece: "d01-D6", Platform: content.TikTok, URL: "https://vm.tiktok.com/EXAMPLE6/", Published: &published}
		r := toBrowserRead(pass.Wanted{Due: pass.Due{Post: post, CheckIn: content.CheckIns[0]}, Numbers: []content.Metric{"views"}})
		if r.Link != "https://vm.tiktok.com/EXAMPLE6/" {
			t.Fatalf("link = %q, want the Post's own link", r.Link)
		}
	})

	t.Run("needs --browser", func(t *testing.T) {
		data, now := dueData(t)
		if _, err := ca(t, now, "due", "--data", data); err == nil || !strings.Contains(err.Error(), "--browser") {
			t.Fatalf("err = %v", err)
		}
	})
}

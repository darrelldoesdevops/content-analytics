package main

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

var jan15 = time.Date(2026, 1, 15, 9, 0, 0, 0, content.Pacific)

func TestCountsForHintsOnlyAtTheSameKindOfRead(t *testing.T) {
	const due = "2026-01-12T17:00:00-08:00"
	for _, tc := range []struct {
		name, observed, asOf string
		want                 bool
	}{
		{"a read inside the Span meets one inside it", "2026-01-12T18:00:00-08:00", "2026-01-13T09:00:00-08:00", true},
		{"a late read meets a read inside the Span", "2026-01-12T18:00:00-08:00", "2026-01-15T09:00:00-08:00", false},
		{"a late read meets a late read", "2026-01-15T09:00:00-08:00", "2026-01-15T10:00:00-08:00", true},
		{"a read past the late window meets a late read", "2026-01-15T09:00:00-08:00", "2026-01-17T09:00:00-08:00", false},
	} {
		if got, err := countsFor("7d", due, tc.observed, tc.asOf); err != nil || got != tc.want {
			t.Errorf("%s: countsFor = %v, %v, want %v", tc.name, got, err, tc.want)
		}
	}
	if got, err := countsFor("1h", due, due, due); err != nil || got {
		t.Errorf("an unknown Check-in: countsFor = %v, %v, want false", got, err)
	}
	for i := range 3 {
		args := []string{due, due, due}
		args[i] = "not a time"
		if _, err := countsFor("7d", args[0], args[1], args[2]); err == nil {
			t.Errorf("countsFor with %q: want an error", args)
		}
	}
}

func TestLateReadOutput(t *testing.T) {
	t.Run("ca read marks a late read wherever its value or Multiple shows", func(t *testing.T) {
		data, _ := dueData(t)
		out := mustCa(t, jan15, "read", "d01-D1", "tiktok", "--views", "5000", "--likes", "100", "--data", data)
		lineWith(t, out, "d01-D1-tiktok", "7d", "partial", "5000", "late,", "16h", "past", "limit")
		lineWith(t, out, "7d", "views", "5000", "manual", "late,", "16h", "past", "limit")
		lineWith(t, out, "7d", "likes", "100", "manual", "late,", "16h", "past", "limit")
		lineWith(t, out, "7d", "likes_per_view", "late,", "16h", "past", "limit")
		if strings.Contains(out, "missed") {
			t.Errorf("a late read is never called missed:\n%s", out)
		}
	})

	t.Run("a read inside the Span carries no late mark", func(t *testing.T) {
		data, now := dueData(t)
		out := mustCa(t, now, "read", "d01-D1", "tiktok", "--views", "5000", "--data", data)
		if strings.Contains(out, "h past limit") {
			t.Fatalf("a read inside the Span is marked late:\n%s", out)
		}
	})

	t.Run("a typed read past the late window stays out of the Check-in", func(t *testing.T) {
		data, _ := dueData(t)
		jan17 := time.Date(2026, 1, 17, 9, 0, 0, 0, content.Pacific)
		out := mustCa(t, jan17, "read", "d01-D1", "tiktok", "--views", "5000", "--data", data)
		lineWith(t, out, "d01-D1-tiktok", "7d", "past", "limit", "—", "—", "0/11")
		if strings.Contains(out, "h past limit") {
			t.Fatalf("a read past the late window is marked as a late read:\n%s", out)
		}
	})

	t.Run("a second late read of the same number is noted as not counting", func(t *testing.T) {
		data, _ := dueData(t)
		mustCa(t, jan15, "read", "d01-D1", "tiktok", "--views", "5000", "--data", data)
		out := mustCa(t, jan15.Add(time.Hour), "read", "d01-D1", "tiktok", "--views", "5100", "--data", data)
		if !strings.Contains(out, "note: 7d views stays 5000 from the earlier") {
			t.Fatalf("want a note that the first late read stays:\n%s", out)
		}
	})

	t.Run("ca recompute picks up a late read already in the store", func(t *testing.T) {
		data, _ := dueData(t)
		mustCa(t, jan15, "read", "d01-D1", "tiktok", "--views", "5000", "--data", data)
		if err := sqlExec(t, data, `UPDATE observations SET status = 'not_yet_read', value = NULL, read_at = NULL, as_of = NULL, age_hours = NULL, kind = NULL, source = NULL, raw_path = NULL WHERE post_id = 'd01-D1-tiktok' AND status = 'read'; DELETE FROM multiples WHERE post_id = 'd01-D1-tiktok'`); err != nil {
			t.Fatal(err)
		}
		lineWith(t, mustCa(t, jan15, "show", "d01-D1-tiktok", "--data", data), "d01-D1-tiktok", "7d", "past", "limit", "—", "—", "0/11")
		mustCa(t, jan15, "recompute", "--no-push", "--data", data)
		lineWith(t, mustCa(t, jan15, "show", "d01-D1-tiktok", "--data", data), "d01-D1-tiktok", "7d", "partial", "5000", "late,", "16h", "past", "limit")
	})
}

func TestDueBrowserLateWindow(t *testing.T) {
	t.Run("lists a browser read until the end of its late window, marked late", func(t *testing.T) {
		data, _ := dueData(t)
		out := mustCa(t, jan15, "due", "--browser", "--data", data)
		for _, want := range []string{
			"4 browser reads due at Thu Jan 15 09:00 PT",
			"d01-D4 tiktok 24h, late, 16h past limit",
			"d01-D1 tiktok 7d, late, 16h past limit",
			"d01-D2 tiktok 7d, late, 16h past limit",
			"d01-D1 instagram 7d, late, 16h past limit",
			"limit     Wed Jan 14 17:02 PT",
			"until     Fri Jan 16 17:02 PT, as a late read",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %q in:\n%s", want, out)
			}
		}
		if i, j := strings.Index(out, "d01-D4 tiktok 24h"), strings.Index(out, "d01-D1 tiktok 7d"); i < 0 || i > j {
			t.Errorf("want D4 first: its late window ends first, Jan 15 17:00:\n%s", out)
		}
		if strings.Contains(out, "d01-D5") || strings.Contains(out, "missed") {
			t.Errorf("D5's 24h late window ended Jan 14 17:00, and nothing is called missed:\n%s", out)
		}
	})

	t.Run("a read inside the Span is listed with no late mark", func(t *testing.T) {
		data, now := dueData(t)
		if out := mustCa(t, now, "due", "--browser", "--data", data); strings.Contains(out, "late") || strings.Contains(out, "until") {
			t.Fatalf("nothing is late on Jan 13:\n%s", out)
		}
	})

	t.Run("a late read recorded is no longer listed", func(t *testing.T) {
		data, _ := dueData(t)
		mustCa(t, jan15, "read", "d01-D4", "tiktok", "--views", "300", "--data", data)
		if out := mustCa(t, jan15, "due", "--browser", "--data", data); strings.Contains(out, "d01-D4") {
			t.Fatalf("D4 was read late:\n%s", out)
		}
	})

	t.Run("listed up to the end of the late window and gone after it", func(t *testing.T) {
		data, _ := dueData(t)
		end := time.Date(2026, 1, 16, 17, 3, 0, 0, content.Pacific)
		out := mustCa(t, end, "due", "--browser", "--data", data)
		if !strings.Contains(out, "1 browser read due") || !strings.Contains(out, "d01-D1 instagram 7d, late, 48h past limit") {
			t.Fatalf("D1 instagram's late window ends at 17:03, included:\n%s", out)
		}
		out = mustCa(t, end.Add(time.Minute), "due", "--browser", "--data", data)
		if !strings.Contains(out, "no browser reads due") {
			t.Fatalf("every late window has ended:\n%s", out)
		}
	})

	t.Run("json carries the late mark and when the late window ends", func(t *testing.T) {
		data, _ := dueData(t)
		var got []struct {
			Post      string `json:"post"`
			Limit     string `json:"limit"`
			Late      string `json:"late"`
			LateUntil string `json:"late_until"`
		}
		out := mustCa(t, jan15, "due", "--browser", "--json", "--data", data)
		if err := json.Unmarshal([]byte(out), &got); err != nil {
			t.Fatalf("%v:\n%s", err, out)
		}
		if len(got) != 4 || got[0].Post != "d01-D4-tiktok" || got[0].Late != "late, 16h past limit" || got[0].Limit != "2026-01-14T17:00:00-08:00" || got[0].LateUntil != "2026-01-15T17:00:00-08:00" {
			t.Fatalf("got %+v", got)
		}
		in := mustCa(t, time.Date(2026, 1, 13, 9, 0, 0, 0, content.Pacific), "due", "--browser", "--json", "--data", data)
		if strings.Contains(in, `"late`) {
			t.Fatalf("a read inside the Span has a late field:\n%s", in)
		}
	})
}

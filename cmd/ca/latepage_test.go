package main

import (
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

var mar25 = time.Date(2026, 3, 25, 9, 0, 0, 0, content.Pacific)

func lateBatchData(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	for _, b := range []string{"t02", "t03", "l01"} {
		mustCa(t, mar25, "import-sheet", "../../testdata/"+b+"-sheet.csv", "--batch", b, "--data", data)
	}
	return data
}

func TestLateReadLeftOutOfOtherBaselines(t *testing.T) {
	data := lateBatchData(t)
	before := lineWith(t, mustCa(t, mar25, "show", "t03-Q1-tiktok", "--data", data), "7d", "views", "5100", "2550", "(30", "posts)", "2.0×")
	out := mustCa(t, mar25, "read", "l01-L1", "tiktok", "--views", "5100", "--data", data)
	lineWith(t, out, "7d", "views", "5100", "2550", "(30", "posts)", "2.0×", "late,", "16h", "past", "limit")
	after := lineWith(t, mustCa(t, mar25, "show", "t03-Q1-tiktok", "--data", data), "7d", "views", "5100", "2550", "(30", "posts)", "2.0×")
	if after != before || strings.Contains(after, "past limit") {
		t.Fatalf("t03-Q1's Baseline moved after a late read of an earlier Post:\nbefore %s\nafter  %s", before, after)
	}
}

func TestLateReadOnThePage(t *testing.T) {
	t.Run("a Batch past limit whose late window is open says a late read can still count", func(t *testing.T) {
		data := lateBatchData(t)
		body := shows(t, data, mar25, "/batches/l01/check-ins/7d",
			`<div><span>Status</span>past limit</div>`,
			`<p class="nr">Past limit: no Post in this Batch was read in time for 7d. A late read typed by hand can still count until Mar 26, marked late.</p>`,
		)
		if strings.Contains(body, "a later read cannot count") {
			t.Error("the page says a later read cannot count while the late window is open")
		}
		shows(t, data, mar25.Add(48*time.Hour), "/batches/l01/check-ins/7d",
			`<p class="nr">Past limit: no Post in this Batch was read in time for 7d, and a later read cannot count.</p>`,
		)
	})

	t.Run("a counted late read makes the Check-in due and shows its mark beside each value and Multiple", func(t *testing.T) {
		data := lateBatchData(t)
		mustCa(t, mar25, "read", "l01-L1", "tiktok", "--views", "5100", "--likes", "51", "--data", data)
		s := served{t, data}
		if got := reads(t, s.ok(mar25, "/api/home"), "due_now"); !strings.Contains(got, "l01 7d") {
			t.Errorf("l01 7d is not due with a counted late read:\n%s", got)
		}
		if got := reads(t, s.ok(mar25, "/api/home"), "past_limit"); strings.Contains(got, "l01 7d") {
			t.Errorf("l01 7d is past limit with a counted late read:\n%s", got)
		}
		read := s.ok(mar25, "/api/batches/l01/check-ins/7d")
		post := find(t, list(t, read, "posts"), "post", "l01-L1-tiktok")
		want(t, numberOf(t, post, "views"), "past_limit_hours", 16, "multiple", 2)
		want(t, numberOf(t, post, "likes_per_view"), "past_limit_hours", 16)
		want(t, numberOf(t, cell(t, s.ok(mar25, "/api/pieces/l01-L1"), "l01-L1-tiktok", "7d"), "views"), "past_limit_hours", 16)

		shows(t, data, mar25, "/batches/l01/check-ins/7d",
			`<div><span>Status</span>due</div>`,
			`2.0× · late, 16h past limit</text>`,
			`<span class="mx x-b2">2.0× <span class="faint">late, 16h past limit</span></span>`,
		)
		shows(t, data, mar25, "/pieces/l01-L1/drawer", `late, 16h past limit`)
		if body := shows(t, data, mar25, "/batches/l01/check-ins/7d"); strings.Contains(body, "missed") {
			t.Error("a late read is never called missed")
		}
	})

	t.Run("a read inside the Span carries no late mark", func(t *testing.T) {
		data := lateBatchData(t)
		s := served{t, data}
		piece := s.ok(mar25, "/api/pieces/t03-Q1")
		if n := numberOf(t, cell(t, piece, "t03-Q1-tiktok", "7d"), "views"); n["past_limit_hours"] != nil {
			t.Errorf("an in-time read carries a late mark: %v", n)
		}
	})
}

package main

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

var dec5 = time.Date(2026, 12, 5, 9, 0, 0, 0, content.Pacific)

func batchData(t *testing.T, data string) string {
	t.Helper()
	apr := time.Date(2026, 4, 20, 9, 0, 0, 0, content.Pacific)
	mustCa(t, apr, "import-sheet", "../../testdata/t02-sheet.csv", "--batch", "t02", "--data", data)
	mustCa(t, apr, "import-sheet", "../../testdata/t03-sheet.csv", "--batch", "t03", "--data", data)
	mustCa(t, time.Date(2026, 11, 27, 9, 0, 0, 0, content.Pacific), "pass", "--checkout-fake", checkoutFake+"vercel", "--data", data)
	mustCa(t, dec5, "import-sheet", "../../testdata/t05-sheet.csv", "--batch", "t05", "--data", data)
	mustCa(t, dec5, "register", "../../testdata/t05", "--data", data)
	return data
}

func metrics(t *testing.T, post map[string]any) []string {
	t.Helper()
	var out []string
	for _, n := range list(t, post, "numbers") {
		out = append(out, n.(map[string]any)["metric"].(string))
	}
	return out
}

func TestBatchReadStepOne(t *testing.T) {
	s := served{t, batchData(t, t.TempDir())}
	read := s.ok(dec5, "/api/batches/t05/check-ins/7d")
	want(t, read, "batch", "t05", "check_in", "7d", "previous_batch", "t03", "due_at", "2026-12-02T19:00:00-08:00", "next", "/api/batches/t05/check-ins/7d/labels")
	posts := list(t, read, "posts")

	t.Run("each Post's metrics lead with its Job's, then every other metric with reads", func(t *testing.T) {
		for post, lead := range map[string]string{
			"t05-R1-tiktok": "views follows_per_view",
			"t05-R2-tiktok": "saves_per_view shares_per_view comments_per_view completion_percent",
			"t05-R5-tiktok": "profile_visits_per_view comments_per_view",
		} {
			got := metrics(t, find(t, posts, "post", post))
			if !strings.HasPrefix(strings.Join(got, " "), lead+" ") {
				t.Errorf("%s leads with %v, want %s", post, got, lead)
			}
			for _, n := range list(t, find(t, posts, "post", post), "numbers") {
				m := n.(map[string]any)
				if m["value"] == nil && !strings.Contains(lead, m["metric"].(string)) {
					t.Errorf("%s lists %s, which has no read and does not lead", post, m["metric"])
				}
			}
		}
		want(t, find(t, posts, "post", "t05-R1-tiktok"), "job", "growth", "route", "/api/pieces/t05-R1", "status", "partial")
	})

	t.Run("a Multiple carries its Benchmarks, and a late read is marked", func(t *testing.T) {
		r1 := find(t, posts, "post", "t05-R1-tiktok")
		fpv := numberOf(t, r1, "follows_per_view")
		want(t, fpv, "value", 1, "multiple", 1)
		want(t, list(t, fpv, "benchmarks")[0].(map[string]any), "name", "follows per view", "as_written", "~2%", "source", "Lana Kearney")
		want(t, numberOf(t, find(t, posts, "post", "t05-R6-tiktok"), "views"), "value", 2500, "late", true)
		want(t, numberOf(t, r1, "views"), "late", false)
	})

	t.Run("this Batch's median against the previous Batch's, per Platform", func(t *testing.T) {
		var views map[string]any
		for _, m := range list(t, read, "medians") {
			if m := m.(map[string]any); m["platform"] == "tiktok" && m["metric"] == "views" {
				views = m
			}
		}
		want(t, views, "median", 2750, "posts", 6, "previous", 3825, "previous_posts", 2)
		first := s.ok(dec5, "/api/batches/t02/check-ins/7d")
		if first["previous_batch"] != nil || list(t, first, "medians")[0].(map[string]any)["previous_missing"] != "no baseline yet" {
			t.Errorf("the first Batch has nothing to set its median against: %v", first["medians"])
		}
	})

	t.Run("checkout visits during the Batch's dates", func(t *testing.T) {
		want(t, field(t, read, "checkout_visits").(map[string]any), "from_day", "2026-11-23", "through_day", "2026-11-25", "visitors", 53, "days_missing", []any{})
	})

	t.Run("an unregistered Piece has no Job and keeps only numbers with reads", func(t *testing.T) {
		t03 := s.ok(dec5, "/api/batches/t03/check-ins/7d")
		want(t, field(t, t03, "checkout_visits").(map[string]any), "visitors", nil, "visitors_missing", "not yet read", "days_missing", []any{"2026-03-20", "2026-03-21", "2026-03-22"})
		q1 := find(t, list(t, t03, "posts"), "post", "t03-Q1-tiktok")
		want(t, q1, "job_missing", "not registered")
		if q1["job"] != nil || metrics(t, q1)[0] != "views" {
			t.Errorf("t03-Q1: %v", q1)
		}
	})

	t.Run("an unknown Batch or a views-only Check-in is 404", func(t *testing.T) {
		for _, path := range []string{"/api/batches/nope/check-ins/7d", "/api/batches/t05/check-ins/24h", "/api/batches/t05/check-ins/24h/labels"} {
			if code, _ := s.get(dec5, path); code != http.StatusNotFound {
				t.Errorf("%s: %d", path, code)
			}
		}
	})
}

func TestBatchReadStepTwo(t *testing.T) {
	s := served{t, batchData(t, t.TempDir())}
	labels := s.ok(dec5, "/api/batches/t05/check-ins/7d/labels")
	want(t, labels, "min_posts", 4)
	groups := list(t, labels, "groups")
	group := func(dimension, value, metric string) map[string]any {
		t.Helper()
		for _, g := range groups {
			if m := g.(map[string]any); m["dimension"] == dimension && m["value"] == value && m["metric"] == metric {
				return m
			}
		}
		t.Fatalf("no %s %s group on %s in %v", dimension, value, metric, groups)
		return nil
	}

	t.Run("a group of 4 Posts or more gives its median Multiple", func(t *testing.T) {
		want(t, group("job", "growth", "views"), "posts", 4, "median_multiple", 1.32)
	})

	t.Run("a group under 4 Posts says too few", func(t *testing.T) {
		trust := group("job", "trust", "views")
		want(t, trust, "posts", 1, "median_multiple_missing", "too few")
		if trust["median_multiple"] != nil {
			t.Errorf("too few Posts still got a median: %v", trust)
		}
	})

	t.Run("a Label with the same value on every compared Piece is skipped", func(t *testing.T) {
		skipped := list(t, labels, "dimensions_skipped")
		if len(skipped) != 1 {
			t.Fatalf("skipped: %v", skipped)
		}
		want(t, skipped[0].(map[string]any), "dimension", "opening", "value", "as-is")
		for _, g := range groups {
			if g.(map[string]any)["dimension"] == "opening" {
				t.Errorf("opening still groups: %v", g)
			}
		}
	})
}

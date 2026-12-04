package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

const sheetHeader = "post,platform,planned_publish_at,actual_publish_at,url,observed_at"

func importRows(t *testing.T, now time.Time, data, batch, header string, rows ...string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), batch+"-sheet.csv")
	if err := os.WriteFile(path, []byte(strings.Join(append([]string{header}, rows...), "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustCa(t, now, "import-sheet", path, "--batch", batch, "--data", data)
}

func registerT05(t *testing.T, now time.Time, data string, edit func(string) string) {
	t.Helper()
	b, err := os.ReadFile("../../testdata/t05/pieces.json")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "pieces.json")
	if err := os.WriteFile(path, []byte(edit(string(b))), 0o644); err != nil {
		t.Fatal(err)
	}
	mustCa(t, now, "register", path, "--labels", "../../testdata/labels.yaml", "--data", data)
}

func previousOf(t *testing.T, s served, at time.Time, batch string) string {
	t.Helper()
	return fmt.Sprint(s.ok(at, batchRoute(batch))["previous_batch"])
}

func batchRoute(batch string) string { return "/api/batches/" + batch + "/check-ins/7d" }

func TestPreviousBatch(t *testing.T) {
	data := t.TempDir()
	importRows(t, dec5, data, "tx", sheetHeader,
		"A1,tiktok,2026-11-12T17:00:00-08:00,,https://example.com/tiktok/xa1,",
		"B1,tiktok,2026-11-06T17:00:00-08:00,,https://example.com/tiktok/xb1,")
	importRows(t, dec5, data, "tw", sheetHeader, "W1,tiktok,2026-11-08T17:00:00-08:00,,https://example.com/tiktok/xw1,")
	s := served{t, data}

	t.Run("a Batch starts at its earliest Post, not its first-listed or latest", func(t *testing.T) {
		if got := previousOf(t, s, dec5, "tw"); got != "tx" {
			t.Errorf("tw's previous Batch is %s, want tx (its B1 went out November 6)", got)
		}
		if got := previousOf(t, s, dec5, "tx"); got != "<nil>" {
			t.Errorf("tx started first, so has no previous Batch, got %s", got)
		}
	})

	t.Run("Batches that start at the same time are ordered by name, every time", func(t *testing.T) {
		tied := []string{"ka", "kb", "kc", "kd", "ke", "kf"}
		data := t.TempDir()
		for i, b := range append(tied, "kz") {
			at := "2026-11-20T17:00:00-08:00"
			if b == "kz" {
				at = "2026-11-21T17:00:00-08:00"
			}
			importRows(t, dec5, data, b, sheetHeader, fmt.Sprintf("P%d,tiktok,%s,,https://example.com/tiktok/k%d,", i, at, i))
		}
		s := served{t, data}
		for range 10 {
			prev := "<nil>"
			for _, b := range append(tied, "kz") {
				if got := previousOf(t, s, dec5, b); got != prev {
					t.Fatalf("%s's previous Batch is %s, want %s (%v all start at the same time)", b, got, prev, tied)
				}
				prev = b
			}
		}
	})
}

func TestBatchMedianOnYouTube(t *testing.T) {
	jan20 := time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)
	bin := buildCa(t, "verify")
	pass := func(t *testing.T, data string) {
		t.Helper()
		if out, err := caBinary(t, bin, "2026-01-20 09:00", "pass", "--youtube", "../../testdata/pass/youtube", "--no-push", "--data", data); err != nil {
			t.Fatalf("pass: %v\n%s", err, out)
		}
	}
	untyped := "C1,youtube,2026-01-08T10:00:00-08:00,,https://example.com/youtube/c1,2026-01-15T11:00:00-08:00,1000,50"

	t.Run("a typed median sets against the previous Batch's Posts of that type only", func(t *testing.T) {
		data := t.TempDir()
		importRows(t, jan20, data, "ta", sheetHeader,
			"Y1,youtube,2026-01-05T17:00:00-08:00,,https://www.youtube.com/watch?v=Shrt0000001,",
			"Y2,youtube,2026-01-06T10:00:00-08:00,,https://www.youtube.com/watch?v=Long0000002,")
		importRows(t, jan20, data, "tb", sheetHeader,
			"Y3,youtube,2026-01-07T19:00:00-08:00,,https://www.youtube.com/watch?v=Live0000003,",
			"Y4,youtube,2026-01-12T09:00:00-08:00,,https://www.youtube.com/watch?v=Shrt0000004,")
		importRows(t, jan20, data, "tc", sheetHeader+",views,likes", untyped)
		pass(t, data)
		s := served{t, data}
		tb := s.ok(jan20, batchRoute("tb"))
		want(t, tb, "previous_batch", "ta")
		want(t, median(t, tb, "youtube", "short", "views"), "median", 3420, "posts", 1, "previous", 2850, "previous_posts", 1)
		want(t, median(t, tb, "youtube", "short", "comments"), "previous", nil, "previous_missing", "past limit (1)")
		live := median(t, tb, "youtube", "live", "views")
		want(t, live, "previous", nil, "previous_missing", "no baseline yet", "previous_posts", 0)

		tc := s.ok(jan20, batchRoute("tc"))
		want(t, tc, "previous_batch", "tb")
		want(t, median(t, tc, "youtube", "<nil>", "views"), "post_type_missing", "type unknown", "median", 1000, "previous", 2066.5, "previous_posts", 2)
	})

	t.Run("Posts outside any Batch are no previous Batch, and give no reason", func(t *testing.T) {
		data := t.TempDir()
		importRows(t, jan20, data, "ta", sheetHeader+",views,likes",
			"Y2,youtube,2026-01-06T10:00:00-08:00,,https://www.youtube.com/watch?v=Long0000002,,,",
			untyped)
		importRows(t, jan20, data, "tb", sheetHeader, "Y4,youtube,2026-01-12T09:00:00-08:00,,https://www.youtube.com/watch?v=Shrt0000004,")
		pass(t, data)
		s := served{t, data}
		ta := s.ok(jan20, batchRoute("ta"))
		want(t, ta, "previous_batch", nil)
		want(t, median(t, ta, "youtube", "<nil>", "views"), "previous", nil, "previous_missing", "no baseline yet")

		tb := s.ok(jan20, batchRoute("tb"))
		want(t, tb, "previous_batch", "ta")
		want(t, median(t, tb, "youtube", "short", "views"), "previous", nil, "previous_missing", "no baseline yet")
		want(t, median(t, tb, "youtube", "short", "comments"), "previous", nil, "previous_missing", "no baseline yet")
	})
}

func TestPreviousMissingWhenReasonsDiffer(t *testing.T) {
	current := "C1,tiktok,2026-11-10T17:00:00-08:00,,https://example.com/tiktok/c1,2026-11-17T18:00:00-08:00,1000,10"
	previousMissing := func(t *testing.T, rows ...string) func(metric string) string {
		t.Helper()
		data := t.TempDir()
		importRows(t, dec5, data, "tq", sheetHeader+",views,saves", rows...)
		importRows(t, dec5, data, "tc", sheetHeader+",views,saves", current)
		s := served{t, data}
		return func(metric string) string {
			t.Helper()
			read := s.ok(dec5, batchRoute("tc"))
			want(t, read, "previous_batch", "tq")
			m := median(t, read, "tiktok", "<nil>", metric)
			want(t, m, "previous", nil, "previous_posts", 0)
			return fmt.Sprint(m["previous_missing"])
		}
	}
	unread := func(post, at string) string {
		return post + ",tiktok," + at + ",,https://example.com/tiktok/" + strings.ToLower(post) + ",,,"
	}

	t.Run("each reason with its Post count, most first", func(t *testing.T) {
		got := previousMissing(t,
			unread("Q1", "2026-12-01T17:00:00-08:00"),
			unread("Q2", "2026-11-01T17:00:00-08:00"),
			unread("Q3", "2026-11-02T17:00:00-08:00"))
		for _, m := range []string{"views", "saves", "saves_per_view"} {
			if g := got(m); g != "past limit (2), not yet read (1)" {
				t.Errorf("%s previous_missing = %q, want %q", m, g, "past limit (2), not yet read (1)")
			}
		}
	})

	t.Run("a tie in count goes by the fixed reason order, every time", func(t *testing.T) {
		got := previousMissing(t,
			unread("Q1", "2026-11-01T17:00:00-08:00"),
			unread("Q2", "2026-12-01T17:00:00-08:00"))
		for range 20 {
			if g := got("views"); g != "not yet read (1), past limit (1)" {
				t.Fatalf("previous_missing = %q, want %q", g, "not yet read (1), past limit (1)")
			}
		}
	})

	t.Run("views is 0 is counted beside past limit", func(t *testing.T) {
		got := previousMissing(t,
			"Q1,tiktok,2026-11-02T17:00:00-08:00,,https://example.com/tiktok/r1,2026-11-09T18:00:00-08:00,0,0",
			unread("Q2", "2026-11-01T17:00:00-08:00"),
			unread("Q3", "2026-11-03T17:00:00-08:00"))
		if g := got("saves_per_view"); g != "past limit (2), views is 0 (1)" {
			t.Errorf("saves_per_view previous_missing = %q, want %q", g, "past limit (2), views is 0 (1)")
		}
	})
}

func TestPerViewMissingNamesWhatIsMissing(t *testing.T) {
	data := t.TempDir()
	importRows(t, dec5, data, "tv", sheetHeader+",views,saves",
		"V1,tiktok,2026-11-23T17:00:00-08:00,,https://example.com/tiktok/v1,2026-11-30T18:00:00-08:00,,12",
		"V2,tiktok,2026-11-23T17:00:00-08:00,,https://example.com/tiktok/v2,2026-11-30T18:00:00-08:00,1000,")
	s := served{t, data}
	for _, post := range []string{"V1", "V2"} {
		n := numberOf(t, cell(t, s.ok(dec5, "/api/pieces/tv-"+post), "tv-"+post+"-tiktok", "7d"), "saves_per_view")
		want(t, n, "value", nil, "value_missing", "past limit")
	}
}

func TestBatchReadDetails(t *testing.T) {
	s := served{t, batchData(t, t.TempDir())}
	read := s.ok(dec5, batchRoute("t05"))
	posts := list(t, read, "posts")

	t.Run("medians and previous medians are rounded to 2 places", func(t *testing.T) {
		want(t, median(t, read, "tiktok", "<nil>", "likes_per_view"), "median", 4.22, "previous", 0.78)
		want(t, median(t, read, "tiktok", "<nil>", "comments_per_view"), "previous", 0.59)
	})

	t.Run("a previous median from 1 Post", func(t *testing.T) {
		want(t, median(t, read, "youtube", "<nil>", "views"), "median", 900, "previous", 800, "previous_posts", 1)
	})

	t.Run("a Benchmark says what it applies to", func(t *testing.T) {
		b := list(t, numberOf(t, find(t, posts, "post", "t05-R2-tiktok"), "completion_percent"), "benchmarks")
		want(t, b[0].(map[string]any), "name", "completion", "applies_to", "videos 30 seconds or shorter")
	})

	t.Run("checkout visits include Darrell's own", func(t *testing.T) {
		want(t, field(t, read, "checkout_visits").(map[string]any), "includes_own_traffic", true)
	})

	t.Run("a per-view number is late when a number it is made from is late", func(t *testing.T) {
		r6 := find(t, posts, "post", "t05-R6-tiktok")
		views, fpv := numberOf(t, r6, "views"), numberOf(t, r6, "follows_per_view")
		want(t, fpv, "late", true, "age_read_hours", views["age_read_hours"])
		want(t, numberOf(t, find(t, posts, "post", "t05-R1-tiktok"), "follows_per_view"), "late", false, "age_read_hours", 169)
		piece := numberOf(t, cell(t, s.ok(dec5, "/api/pieces/t05-R6"), "t05-R6-tiktok", "7d"), "follows_per_view")
		want(t, piece, "late", true, "age_read_hours", views["age_read_hours"])
	})
}

func TestBatchLabelGroups(t *testing.T) {
	s := served{t, batchData(t, t.TempDir())}
	groups := list(t, s.ok(dec5, batchRoute("t05")+"/labels"), "groups")
	group := func(dimension, value, metric string) map[string]any {
		t.Helper()
		for _, g := range groups {
			if m := g.(map[string]any); m["dimension"] == dimension && m["value"] == value && m["metric"] == metric {
				return m
			}
		}
		t.Fatalf("no %s %s group on %s", dimension, value, metric)
		return nil
	}

	t.Run("under 4 Posts is too few, even with no Multiple", func(t *testing.T) {
		want(t, group("job", "sales", "likes"), "posts", 2, "multiples", 0, "median_multiple", nil, "median_multiple_missing", "too few")
	})

	t.Run("4 Posts with only 3 Multiples is too few", func(t *testing.T) {
		want(t, group("look", "talking-head", "views"), "posts", 4, "multiples", 3, "median_multiple", nil, "median_multiple_missing", "too few")
	})

	t.Run("groups go by Label, then value, then metric", func(t *testing.T) {
		var order []string
		for _, m := range content.Metrics() {
			order = append(order, string(m.Name))
		}
		for _, pv := range content.PerViews() {
			order = append(order, string(pv.Name))
		}
		var dims []string
		for _, d := range content.Dimensions {
			dims = append(dims, string(d))
		}
		before := func(a, b map[string]any) bool {
			if c := slices.Index(dims, a["dimension"].(string)) - slices.Index(dims, b["dimension"].(string)); c != 0 {
				return c < 0
			}
			if c := strings.Compare(a["value"].(string), b["value"].(string)); c != 0 {
				return c < 0
			}
			return slices.Index(order, a["metric"].(string)) < slices.Index(order, b["metric"].(string))
		}
		for i := 1; i < len(groups); i++ {
			if a, b := groups[i-1].(map[string]any), groups[i].(map[string]any); !before(a, b) {
				t.Fatalf("group %d (%v) comes before group %d (%v)", i-1, a, i, b)
			}
		}
		if first := groups[0].(map[string]any); first["value"] != "growth" || first["metric"] != "views" {
			t.Errorf("first group: %v", first)
		}
	})
}

func TestBatchReadRegisteredLabels(t *testing.T) {
	data := t.TempDir()
	mustCa(t, dec5, "import-sheet", "../../testdata/t05-sheet.csv", "--batch", "t05", "--data", data)
	registerT05(t, dec5, data, func(s string) string {
		s = strings.Replace(s, `"name": "R1", "job": "growth", `, `"name": "R1", `, 1)
		return strings.ReplaceAll(s, `, "cta_delivery": "spoken"`, "")
	})
	s := served{t, data}

	t.Run("a registered Piece with no Job has a null Job", func(t *testing.T) {
		r1 := find(t, list(t, s.ok(dec5, batchRoute("t05")), "posts"), "post", "t05-R1-tiktok")
		want(t, r1, "job", nil, "job_missing", "not registered")
	})

	t.Run("a Label no compared Piece has is not skipped", func(t *testing.T) {
		labels := s.ok(dec5, batchRoute("t05")+"/labels")
		for _, d := range list(t, labels, "dimensions_skipped") {
			if d.(map[string]any)["dimension"] == "cta_delivery" {
				t.Errorf("cta_delivery skipped though no Piece has it: %v", d)
			}
		}
	})

	t.Run("a Piece's Job comes from that Piece, not one whose name differs only in case", func(t *testing.T) {
		registerT05(t, dec5.Add(time.Hour), data, func(s string) string {
			return strings.Replace(s, `"batch": "t05"`, `"batch": "T05"`, 1)
		})
		r1 := find(t, list(t, s.ok(dec5, batchRoute("t05")), "posts"), "post", "t05-R1-tiktok")
		want(t, r1, "job", nil, "job_missing", "not registered")
	})
}

func TestBatchCheckoutRefusedDay(t *testing.T) {
	data := t.TempDir()
	nov27 := time.Date(2026, 11, 27, 9, 0, 0, 0, content.Pacific)
	mustCa(t, nov27, "pass", "--checkout-fake", checkoutFake+"vercel", "--data", data)
	mustCa(t, nov27.AddDate(0, 1, 0), "pass", "--checkout-fake", checkoutFake+"vercel", "--data", data)
	importRows(t, dec5, data, "tk", sheetHeader,
		"K1,tiktok,2026-11-28T09:00:00-08:00,,https://example.com/tiktok/k1,",
		"K2,tiktok,2026-11-28T17:00:00-08:00,,https://example.com/tiktok/k2,")
	importRows(t, dec5, data, "tm", sheetHeader,
		"M1,tiktok,2026-11-28T10:00:00-08:00,,https://example.com/tiktok/m1,",
		"M2,tiktok,2026-11-29T10:00:00-08:00,,https://example.com/tiktok/m2,")
	importRows(t, dec5, data, "tn", sheetHeader,
		"N1,tiktok,2026-11-27T10:00:00-08:00,,https://example.com/tiktok/n1,",
		"N2,tiktok,2026-11-28T10:00:00-08:00,,https://example.com/tiktok/n2,")
	s := served{t, data}
	refused := "Vercel answered 402 Upgrade to query this range"

	t.Run("every missing day refused gives Vercel's words, as home does", func(t *testing.T) {
		visits := field(t, s.ok(dec5, batchRoute("tk")), "checkout_visits").(map[string]any)
		want(t, visits, "from_day", "2026-11-28", "through_day", "2026-11-28", "visitors", nil, "visitors_missing", refused, "days_missing", []any{"2026-11-28"})
		day := find(t, list(t, field(t, s.ok(dec5, "/api/home"), "checkout_pace"), "by_day"), "day", "2026-11-28")
		want(t, day, "visitors_missing", visits["visitors_missing"])
	})

	t.Run("a refused day beside a day not yet read is not yet read, whichever comes first", func(t *testing.T) {
		db, err := store.OpenRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		_, err = db.Exec(`UPDATE checkout_visits SET status = 'not_read', visitors = NULL, pageviews = NULL, read_at = NULL, raw_path = NULL WHERE span = 'day' AND from_day IN ('2026-11-27', '2026-11-29')`)
		if cerr := db.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			t.Fatal(err)
		}
		home := list(t, field(t, s.ok(dec5, "/api/home"), "checkout_pace"), "by_day")
		want(t, find(t, home, "day", "2026-11-29"), "visitors", nil, "visitors_missing", "not yet read")
		want(t, field(t, s.ok(dec5, batchRoute("tm")), "checkout_visits").(map[string]any),
			"visitors", nil, "visitors_missing", "not yet read", "days_missing", []any{"2026-11-28", "2026-11-29"})
		want(t, field(t, s.ok(dec5, batchRoute("tn")), "checkout_visits").(map[string]any),
			"visitors", nil, "visitors_missing", "not yet read", "days_missing", []any{"2026-11-27", "2026-11-28"})
	})
}

func TestPerViewLateAndAge(t *testing.T) {
	data := t.TempDir()
	importRows(t, dec5, data, "tp", sheetHeader+",views,follows_attributed",
		"L1,tiktok,2026-11-23T17:00:00-08:00,,https://example.com/tiktok/l1,2026-11-30T18:00:00-08:00,1000,",
		"L2,tiktok,2026-11-23T17:00:00-08:00,,https://example.com/tiktok/l2,2026-11-30T18:00:00-08:00,,40",
		"L3,tiktok,2026-11-23T17:00:00-08:00,,https://example.com/tiktok/l3,2026-11-30T19:00:00-08:00,,30",
		"L4,tiktok,2026-11-23T17:00:00-08:00,,https://example.com/tiktok/l4,2026-11-30T19:00:00-08:00,1000,",
		"L5,tiktok,2026-11-23T17:00:00-08:00,,https://example.com/tiktok/l5,2026-11-30T19:00:00-08:00,,30")
	for _, r := range []struct{ piece, flag, at string }{
		{"tp-L1", "--follows-attributed", "2026-12-01 19:00"},
		{"tp-L2", "--views", "2026-12-01 19:00"},
		{"tp-L3", "--views", "2026-12-01 05:00"},
		{"tp-L4", "--follows-attributed", "2026-12-01 06:00"},
		{"tp-L5", "--views", "2026-12-01 17:00"},
	} {
		mustCa(t, dec5, "read", r.piece, "tiktok", r.flag, "50", "--at", r.at, "--data", data)
	}
	s := served{t, data}
	for _, c := range []struct {
		post, why string
		late      bool
		age       float64
	}{
		{"L1", "only follows was read late", true, 194},
		{"L2", "only views was read late", true, 194},
		{"L3", "views was read later, neither late", false, 180},
		{"L4", "follows was read later, neither late", false, 181},
		{"L5", "views was read at exactly 192 hours, the late line", false, 192},
	} {
		t.Run(c.why, func(t *testing.T) {
			n := numberOf(t, cell(t, s.ok(dec5, "/api/pieces/tp-"+c.post), "tp-"+c.post+"-tiktok", "7d"), "follows_per_view")
			want(t, n, "late", c.late, "age_read_hours", c.age)
		})
	}
}

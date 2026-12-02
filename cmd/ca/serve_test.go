package main

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/page"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func servedData(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	apr := time.Date(2026, 4, 20, 9, 0, 0, 0, content.Pacific)
	mustCa(t, apr, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
	mustCa(t, apr, "register", "../../testdata/t01", "--data", data)
	mustCa(t, apr, "read", "t01-A1", "instagram", "--views", "0", "--likes", "0", "--at", "2026-01-12 18:00", "--data", data)
	mustCa(t, apr, "import-sheet", "../../testdata/t02-sheet.csv", "--batch", "t02", "--data", data)
	mustCa(t, apr, "import-sheet", "../../testdata/t03-sheet.csv", "--batch", "t03", "--data", data)
	mustCa(t, apr, "read", "t03-Q1", "youtube", "--views", "300", "--at", "2026-03-22 07:00", "--data", data)
	mustCa(t, apr, "read", "t03-Q1", "youtube", "--thumbnail-impressions", "5000", "--thumbnail-ctr-percent", "4.2", "--at", "2026-03-27 19:00", "--data", data)
	nov27 := time.Date(2026, 11, 27, 9, 0, 0, 0, content.Pacific)
	mustCa(t, nov27, "pass", "--checkout-fake", checkoutFake+"vercel", "--data", data)
	mustCa(t, nov27.AddDate(0, 0, 1), "pass", "--checkout-fake", checkoutFake+"expired", "--data", data)
	return data
}

type served struct {
	t    *testing.T
	data string
}

func (s served) get(at time.Time, path string) (int, map[string]any) {
	s.t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = "127.0.0.1:8047"
	page.Handler(s.data, func() time.Time { return at }).ServeHTTP(rec, req)
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		s.t.Fatalf("%s: Content-Type %q", path, ct)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		s.t.Fatalf("%s: %v\n%s", path, err, rec.Body)
	}
	return rec.Code, body
}

func (s served) ok(at time.Time, path string) map[string]any {
	s.t.Helper()
	code, body := s.get(at, path)
	if code != http.StatusOK {
		s.t.Fatalf("%s: %d %v", path, code, body)
	}
	return body
}

func field(t *testing.T, v any, path string) any {
	t.Helper()
	for _, k := range strings.Split(path, ".") {
		m, ok := v.(map[string]any)
		if !ok {
			t.Fatalf("%s: %v is not an object", path, v)
		}
		if v, ok = m[k]; !ok {
			t.Fatalf("%s: no %q in %v", path, k, m)
		}
	}
	return v
}

func list(t *testing.T, v any, path string) []any {
	t.Helper()
	l, ok := field(t, v, path).([]any)
	if !ok {
		t.Fatalf("%s is not a list: %v", path, field(t, v, path))
	}
	return l
}

func find(t *testing.T, l []any, key, value string) map[string]any {
	t.Helper()
	for _, e := range l {
		if m, ok := e.(map[string]any); ok && m[key] == value {
			return m
		}
	}
	t.Fatalf("no %s %q in %v", key, value, l)
	return nil
}

func want(t *testing.T, got map[string]any, pairs ...any) {
	t.Helper()
	for i := 0; i < len(pairs); i += 2 {
		k := pairs[i].(string)
		if g := field(t, got, k); fmt.Sprint(g) != fmt.Sprint(pairs[i+1]) {
			t.Errorf("%s = %v, want %v (in %v)", k, g, pairs[i+1], got)
		}
	}
}

func cell(t *testing.T, piece map[string]any, post, checkIn string) map[string]any {
	t.Helper()
	return find(t, list(t, find(t, list(t, piece, "posts"), "id", post), "check_ins"), "check_in", checkIn)
}

func numberOf(t *testing.T, c map[string]any, metric string) map[string]any {
	t.Helper()
	return find(t, list(t, c, "numbers"), "metric", metric)
}

func TestServeHome(t *testing.T) {
	s := served{t, servedData(t)}
	mar28 := time.Date(2026, 3, 28, 9, 0, 0, 0, content.Pacific)

	t.Run("checkout pace counts visitors since November 23 against 1,000, per day, with Maria's Benchmark beside it", func(t *testing.T) {
		pace := field(t, s.ok(time.Date(2026, 11, 28, 12, 0, 0, 0, content.Pacific), "/api/home"), "checkout_pace").(map[string]any)
		want(t, pace,
			"from_day", "2026-11-23", "through_day", "2026-11-27", "as_of", "2026-11-27T09:00:00-08:00",
			"visitors", 83, "pageviews", 103, "goal_visitors", 1000, "basis", "vercel_count", "days_missing", []any{},
			"days_counted", 4.38, "visitors_per_day", 18.97, "pageviews_per_day", 23.54, "includes_own_traffic", true,
			"benchmark.name", "checkout views", "benchmark.low", 50, "benchmark.high", 100, "benchmark.source", "Maria Wendt")
		days := list(t, pace, "by_day")
		want(t, find(t, days, "day", "2026-11-25"), "visitors", 0, "pageviews", 0)
		unread := find(t, days, "day", "2026-11-27")
		if unread["visitors"] != nil || unread["visitors_missing"] != "not yet read" {
			t.Errorf("an unread day must be null with a reason, never 0: %v", unread)
		}
	})

	t.Run("checkout pace with no checkout read is null with a reason, never 0", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, mar28, "import-sheet", "../../testdata/t03-sheet.csv", "--batch", "t03", "--data", data)
		pace := field(t, served{t, data}.ok(mar28, "/api/home"), "checkout_pace").(map[string]any)
		if pace["visitors"] != nil || pace["visitors_missing"] != "not yet read" || pace["visitors_per_day"] != nil || pace["visitors_per_day_missing"] != "not yet read" || pace["days_counted_missing"] != "not yet read" || pace["goal_visitors"] != float64(1000) {
			t.Fatalf("pace with nothing read: %v", pace)
		}
	})

	t.Run("a source the last pass skipped says why and how many days it is unread", func(t *testing.T) {
		skipped := list(t, s.ok(time.Date(2026, 11, 30, 9, 0, 0, 0, content.Pacific), "/api/home"), "sources_skipped")
		if len(skipped) != 1 {
			t.Fatalf("sources_skipped: %v", skipped)
		}
		want(t, skipped[0].(map[string]any), "source", "checkout", "skipped_on", "2026-11-28", "last_read_on", "2026-11-27", "days_unread", 3,
			"reason", "Vercel refused the Vercel CLI's login (403); run `vercel login` as an account that can read the checkout project")
		earlier := list(t, s.ok(time.Date(2026, 3, 28, 9, 0, 0, 0, content.Pacific), "/api/home"), "sources_skipped")
		want(t, earlier[0].(map[string]any), "days_unread", 0)
	})

	t.Run("due now lists Batch Check-ins whose last Post is due and packaging reads, each with the route it opens", func(t *testing.T) {
		home := s.ok(mar28, "/api/home")
		due := list(t, home, "due_now")
		var got []string
		for _, d := range due {
			m := d.(map[string]any)
			who := m["batch"]
			if who == nil {
				who = m["post"]
			}
			got = append(got, fmt.Sprint(m["read"], " ", who, " ", m["check_in"], " ", m["route"]))
		}
		wantDue := []string{
			"batch t01 7d /api/batches/t01/check-ins/7d",
			"batch t01 28d /api/batches/t01/check-ins/28d",
			"batch t02 7d /api/batches/t02/check-ins/7d",
			"packaging t03-Q1-youtube 7d /api/posts/t03-Q1-youtube/packaging/7d",
		}
		if strings.Join(got, "\n") != strings.Join(wantDue, "\n") {
			t.Fatalf("due now:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(wantDue, "\n"))
		}
		want(t, due[2].(map[string]any), "due_at", "2026-03-19T18:00:00-07:00")
		upcoming := list(t, home, "upcoming")
		var next []string
		for _, u := range upcoming {
			m := u.(map[string]any)
			next = append(next, fmt.Sprint(m["batch"], " ", m["check_in"], " ", m["due_at"]))
		}
		if got := strings.Join(next, "\n"); got != "t03 7d 2026-03-29T17:00:00-07:00\nt02 28d 2026-04-09T18:00:00-07:00\nt03 28d 2026-04-19T17:00:00-07:00" {
			t.Fatalf("upcoming:\n%s", got)
		}
		for _, k := range []string{"advice", "standout", "flag"} {
			if b, _ := json.Marshal(home); strings.Contains(string(b), k) {
				t.Errorf("home says %q: the page asks, Darrell decides", k)
			}
		}
	})

	t.Run("a Call for a Batch Check-in takes it off the due list", func(t *testing.T) {
		data := servedData(t)
		db, err := store.OpenRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO calls (made_on, batch, check_in, worked, recorded_at) VALUES ('2026-03-27', 't02', '7d', 'made-up', '2026-03-27T17:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		_ = db.Close()
		for _, d := range list(t, served{t, data}.ok(mar28, "/api/home"), "due_now") {
			if m := d.(map[string]any); m["batch"] == "t02" {
				t.Fatalf("t02 7d is still due after its Call: %v", m)
			}
		}
	})

	t.Run("the latest Batch's progress counts its Posts by Check-in status", func(t *testing.T) {
		latest := field(t, s.ok(mar28, "/api/home"), "latest_batch").(map[string]any)
		want(t, latest, "batch", "t03", "pieces", 3, "posts", 4)
		want(t, find(t, list(t, latest, "check_ins"), "check_in", "7d"),
			"due_at", "2026-03-29T17:00:00-07:00", "posts_by_status.partial", 3, "posts_by_status.upcoming", 1)
	})

	t.Run("the last Pieces are newest first, each with its route", func(t *testing.T) {
		pieces := list(t, s.ok(mar28, "/api/home"), "last_pieces")
		if len(pieces) != 10 {
			t.Fatalf("%d pieces, want 10", len(pieces))
		}
		want(t, pieces[0].(map[string]any), "id", "t03-Q3", "batch", "t03", "route", "/api/pieces/t03-Q3", "publish_at", "2026-03-22T17:00:00-07:00", "platforms", []any{"tiktok"})
		want(t, pieces[3].(map[string]any), "id", "t02-P40")
	})
}

func TestServePiece(t *testing.T) {
	s := served{t, servedData(t)}
	mar28 := time.Date(2026, 3, 28, 9, 0, 0, 0, content.Pacific)

	t.Run("each read number carries its Multiple, or no baseline yet", func(t *testing.T) {
		q1 := s.ok(mar28, "/api/pieces/t03-Q1")
		want(t, q1, "piece.id", "t03-Q1", "piece.batch", "t03", "piece.name", "Q1")
		tiktok := cell(t, q1, "t03-Q1-tiktok", "7d")
		want(t, tiktok, "status", "partial", "due_at", "2026-03-27T17:00:00-07:00")
		want(t, numberOf(t, tiktok, "views"), "value", 5100, "baseline", 2550, "baseline_posts", 30, "multiple", 2, "age_read_hours", 169, "late", false)
		likes := numberOf(t, tiktok, "likes")
		want(t, likes, "value", 40, "baseline", 0, "baseline_posts", 30, "multiple_missing", "no baseline yet")
		if likes["multiple"] != nil {
			t.Errorf("a Baseline of 0 gives no Multiple: %v", likes)
		}
		want(t, numberOf(t, tiktok, "follows_per_view"), "value", 1, "unit", "percent", "per_view", true, "multiple", 1)
		yt := numberOf(t, cell(t, q1, "t03-Q1-youtube", "7d"), "views")
		if yt["multiple"] != nil || yt["multiple_missing"] != "no baseline yet" || yt["baseline"] != nil {
			t.Errorf("a Post no other Post can be compared with: %v", yt)
		}
	})

	t.Run("a missing number is null with not yet read or past limit, never 0", func(t *testing.T) {
		saves := numberOf(t, cell(t, s.ok(mar28, "/api/pieces/t03-Q1"), "t03-Q1-tiktok", "7d"), "saves")
		if saves["value"] != nil || saves["value_missing"] != "not yet read" || saves["multiple"] != nil {
			t.Errorf("unread saves inside the window: %v", saves)
		}
		later := s.ok(time.Date(2026, 4, 20, 9, 0, 0, 0, content.Pacific), "/api/pieces/t03-Q1")
		if saves := numberOf(t, cell(t, later, "t03-Q1-tiktok", "7d"), "saves"); saves["value"] != nil || saves["value_missing"] != "past limit" {
			t.Errorf("unread saves past the limit: %v", saves)
		}
		views := numberOf(t, cell(t, later, "t03-Q1-tiktok", "24h"), "views")
		if views["value"] != nil || views["value_missing"] != "past limit" {
			t.Errorf("24h views never read: %v", views)
		}
		q3 := cell(t, s.ok(mar28, "/api/pieces/t03-Q3"), "t03-Q3-tiktok", "7d")
		want(t, q3, "status", "upcoming", "numbers_read", 0)
		for _, n := range list(t, q3, "numbers") {
			if m := n.(map[string]any); m["value"] != nil || m["value_missing"] != "not yet read" {
				t.Errorf("an upcoming Check-in's number: %v", m)
			}
		}
		for _, n := range list(t, cell(t, s.ok(mar28, "/api/pieces/t03-Q1"), "t03-Q1-tiktok", "7d"), "numbers") {
			if m := n.(map[string]any); m["metric"] == "thumbnail_impressions" {
				t.Errorf("a number TikTok does not have is listed: %v", m)
			}
		}
	})

	t.Run("a per-view rate over 0 views is null with views is 0", func(t *testing.T) {
		likes := numberOf(t, cell(t, s.ok(mar28, "/api/pieces/t01-A1"), "t01-A1-instagram", "7d"), "likes_per_view")
		if likes["value"] != nil || likes["value_missing"] != "views is 0" || likes["multiple_missing"] != "views is 0" {
			t.Errorf("likes per view over 0 views: %v", likes)
		}
	})

	t.Run("every missing reason is one the package documents", func(t *testing.T) {
		documented := map[string]bool{"not yet read": true, "past limit": true, "no baseline yet": true, "no publish time": true, "views is 0": true, "not registered": true, "type unknown": true}
		var walk func(v any)
		walk = func(v any) {
			switch v := v.(type) {
			case map[string]any:
				for k, x := range v {
					if r, ok := x.(string); ok && strings.HasSuffix(k, "_missing") && !documented[r] {
						t.Errorf("%s: undocumented reason %q", k, r)
					}
					walk(x)
				}
			case []any:
				for _, x := range v {
					walk(x)
				}
			}
		}
		walk(s.ok(mar28, "/api/home"))
		walk(s.ok(time.Date(2026, 11, 28, 12, 0, 0, 0, content.Pacific), "/api/home"))
		for _, path := range []string{"/api/pieces/t03-Q1", "/api/pieces/t01-A1", "/api/pieces/t01-A3", "/api/pieces/t03-Q3"} {
			walk(s.ok(mar28, path))
		}
	})

	t.Run("a late read keeps the age it was actually read at", func(t *testing.T) {
		views := numberOf(t, cell(t, s.ok(mar28, "/api/pieces/t03-Q1"), "t03-Q1-youtube", "24h"), "views")
		want(t, views, "value", 300, "age_read_hours", 38, "late", true, "read_at", "2026-03-22T07:00:00-07:00", "source", "manual")
	})

	t.Run("packaging numbers sit beside the grid", func(t *testing.T) {
		packaging := list(t, s.ok(mar28, "/api/pieces/t03-Q1"), "packaging")
		if len(packaging) != 1 {
			t.Fatalf("packaging: %v", packaging)
		}
		p := packaging[0].(map[string]any)
		want(t, p, "post", "t03-Q1-youtube", "check_in", "7d")
		want(t, numberOf(t, p, "thumbnail_impressions"), "value", 5000)
		want(t, numberOf(t, p, "thumbnail_ctr_percent"), "value", 4.2)
		if avg := numberOf(t, p, "average_watch_seconds"); avg["value"] != nil || avg["value_missing"] != "not yet read" {
			t.Errorf("average view duration not read: %v", avg)
		}
		if got := list(t, s.ok(mar28, "/api/pieces/t03-Q2"), "packaging"); len(got) != 0 {
			t.Errorf("a Piece without packaging numbers: %v", got)
		}
	})

	t.Run("the Piece's Labels, or null when it was never registered", func(t *testing.T) {
		a2 := s.ok(mar28, "/api/pieces/t01-A2")
		want(t, a2, "labels.job", "trust", "labels.topic", "help-desk-to-devops", "labels.format", "what-i-got-wrong",
			"labels.look", "whiteboard", "labels.opening", "teaser", "labels.call_to_action", "none", "labels.tactic", "Draw the ticket queue on the whiteboard")
		q1 := s.ok(mar28, "/api/pieces/t03-Q1")
		if q1["labels"] != nil || q1["labels_missing"] != "not registered" {
			t.Errorf("unregistered Piece: %v %v", q1["labels"], q1["labels_missing"])
		}
	})

	t.Run("an unknown Piece is 404", func(t *testing.T) {
		if code, body := s.get(mar28, "/api/pieces/nope"); code != http.StatusNotFound || !strings.Contains(fmt.Sprint(body["error"]), "nope") {
			t.Fatalf("%d %v", code, body)
		}
	})
}

func TestServeOpensReadOnly(t *testing.T) {
	data := t.TempDir()
	if code, body := (served{t, data}).get(time.Now(), "/api/home"); code != http.StatusServiceUnavailable || !strings.Contains(fmt.Sprint(body["error"]), "ca restore") {
		t.Fatalf("a missing store: %d %v", code, body)
	}
	db, err := store.OpenRecord(data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	ro, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	_, err = ro.Exec(`INSERT INTO calls (made_on, batch, check_in, recorded_at) VALUES ('2026-03-27', 't02', '7d', '2026-03-27T17:00:00Z')`)
	_ = ro.Close()
	if err == nil || !strings.Contains(err.Error(), "readonly") {
		t.Fatalf("the handle serve reads through took a write: %v", err)
	}
	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(`INSERT INTO calls (made_on, batch, check_in, recorded_at) VALUES ('2026-03-27', 't02', '7d', '2026-03-27T17:00:00Z')`); err != nil {
		t.Fatal(err)
	}
	if code, _ := (served{t, data}).get(time.Now(), "/api/home"); code != http.StatusOK {
		t.Fatalf("a read during a write got %d", code)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("serve blocked the write: %v", err)
	}
}

func TestServeRefusesOtherHosts(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/home", nil)
	req.Host = "rebound.example.com:8047"
	page.Handler(t.TempDir(), time.Now).ServeHTTP(rec, req)
	if rec.Code != http.StatusMisdirectedRequest {
		t.Fatalf("a request for another host got %d: %s", rec.Code, rec.Body)
	}
}

func TestServeListensOnLoopbackOnly(t *testing.T) {
	ln, err := listen(0)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	addr := ln.Addr().(*net.TCPAddr)
	if !addr.IP.Equal(net.IPv4(127, 0, 0, 1)) || addr.Port == 0 {
		t.Fatalf("listens on %s", addr)
	}
}

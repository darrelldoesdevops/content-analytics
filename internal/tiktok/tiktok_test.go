package tiktok_test

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
	"github.com/darrelldoesdevops/content-analytics/internal/tiktok"
	"github.com/darrelldoesdevops/content-analytics/internal/tiktok/studiofake"
)

const (
	studioDir = "../../testdata/tiktok/studio"
	post1     = "https://www.tiktok.com/@made.up.creator/video/7450000000000000001"
	post2     = "https://www.tiktok.com/@made.up.creator/video/7450000000000000002"
	post3     = "https://www.tiktok.com/@made.up.creator/video/7450000000000000003"
	post4     = "https://www.tiktok.com/@made.up.creator/video/7450000000000000004"
)

var passTime = time.Date(2026, 1, 13, 18, 0, 0, 0, content.Pacific)

func clock(t time.Time) func() time.Time { return func() time.Time { return t } }

func startStudio(t *testing.T, dir string) *studiofake.Studio {
	t.Helper()
	s, err := studiofake.Start(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func collectors(s *studiofake.Studio, data string) []pass.Collector {
	return []pass.Collector{tiktok.New(s.Browser, s.URL, s.Handle), tiktok.NewExport(s.Browser, s.URL, data)}
}

func runPass(t *testing.T, data string, cs []pass.Collector, now time.Time) pass.Result {
	t.Helper()
	db, err := store.OpenRecord(data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	res, err := pass.Run(db, data, cs, clock(now))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func query(t *testing.T, data, q string, args ...any) *sql.Rows {
	t.Helper()
	db, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	rows, err := db.Query(q, args...)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = rows.Close() })
	return rows
}

func number(t *testing.T, data, post, checkIn, metric string) (*float64, string) {
	t.Helper()
	rows := query(t, data, `SELECT o.value, o.status FROM observations o JOIN posts p ON p.id = o.post_id WHERE p.url = ? AND o.check_in = ? AND o.metric = ?`, post, checkIn, metric)
	if !rows.Next() {
		t.Fatalf("no observation %s %s %s", post, checkIn, metric)
	}
	var v sql.NullFloat64
	var status string
	if err := rows.Scan(&v, &status); err != nil {
		t.Fatal(err)
	}
	if !v.Valid {
		return nil, status
	}
	return &v.Float64, status
}

func TestPass(t *testing.T) {
	data := t.TempDir()
	s := startStudio(t, studioDir)
	res := runPass(t, data, collectors(s, data), passTime)

	t.Run("lists every Post and reads only the due ones", func(t *testing.T) {
		src := res.Record.Sources[0]
		if src.Source != tiktok.Source || src.Status != "read" || src.Listed != 8 || len(src.NewPosts) != 8 || len(src.Notes) != 33 {
			t.Fatalf("tiktok source %+v", src)
		}
		var due []string
		for _, d := range src.Due {
			due = append(due, d.Post+" "+d.CheckIn)
		}
		want := "tiktok7450000000000000001-tiktok 7d,tiktok7450000000000000002-tiktok 7d,tiktok7450000000000000003-tiktok 24h"
		if strings.Join(due, ",") != want {
			t.Fatalf("due %v, want %s (the 15-minute-old Post is not due)", due, want)
		}
	})

	t.Run("each item_list response and each passed-over item is a note in run_records", func(t *testing.T) {
		rows := query(t, data, `SELECT notes FROM run_records WHERE source = 'tiktok'`)
		var text string
		if !rows.Next() || rows.Scan(&text) != nil {
			t.Fatal("no run_records row for tiktok")
		}
		var notes []string
		if err := json.Unmarshal([]byte(text), &notes); err != nil || len(notes) != 33 {
			t.Fatalf("run_records.notes = %s (%v)", text, err)
		}
		for i, want := range []string{
			"item_list response 1: sent keys cursor,query,size; 33 items, has_more true",
			"item_list response 2: sent keys cursor,query,size; 5 items, has_more false",
			"item_list response 3: sent keys cursor,query,size; 0 items, has_more false",
			"7460000000000000000: not published yet (post_time after this read)",
		} {
			if notes[i] != want {
				t.Errorf("note %d = %q, want %q", i, notes[i], want)
			}
		}
		if notes[32] != "7450000000000000005: in review" {
			t.Errorf("last note %q", notes[32])
		}
		if strings.Contains(text, "made-up-scheduled") || strings.Contains(text, "made-up-published") {
			t.Error("a value the page sent reached the run record")
		}
	})

	t.Run("insight numbers fill the 7d Check-in", func(t *testing.T) {
		for _, c := range []struct {
			metric string
			want   float64
		}{
			{"views", 12000}, {"likes", 840}, {"comments", 63}, {"shares", 41}, {"saves", 120},
			{"average_watch_seconds", 8.6}, {"completion_percent", 21.4}, {"follows_attributed", 17},
			{"three_second_hold_percent", 62}, {"for_you_percent", 87}, {"search_percent", 6},
		} {
			v, status := number(t, data, post1, "7d", c.metric)
			if v == nil || status != "read" || *v < c.want-1e-9 || *v > c.want+1e-9 {
				t.Errorf("7d %s = %v (%s), want %v", c.metric, v, status, c.want)
			}
		}
	})

	t.Run("a field absent from the JSON stays missing, never 0", func(t *testing.T) {
		for _, m := range []string{"saves", "completion_percent", "three_second_hold_percent", "search_percent"} {
			if v, status := number(t, data, post2, "7d", m); v != nil || status != "not_yet_read" {
				t.Errorf("post 2 7d %s = %v (%s), want missing", m, *v, status)
			}
		}
		if v, _ := number(t, data, post2, "7d", "for_you_percent"); v == nil || *v != 92 {
			t.Errorf("post 2 7d for_you_percent = %v, want 92", v)
		}
	})

	t.Run("24h views come from the hourly views", func(t *testing.T) {
		rows := query(t, data, `SELECT n.value, n.kind, n.as_of FROM numbers n JOIN posts p ON p.id = n.post_id WHERE p.url = ? AND n.metric = 'views' AND n.kind = 'daily'`, post1)
		var v float64
		var kind, asOf string
		if !rows.Next() || rows.Scan(&v, &kind, &asOf) != nil || v != 3800 || asOf != "2026-01-07T02:00:00Z" {
			t.Fatalf("post 1 hourly views %v %s %s, want 3800 daily as of 18:00 PT the day after publishing", v, kind, asOf)
		}
		if v, status := number(t, data, post3, "24h", "views"); v == nil || *v != 996 || status != "read" {
			t.Fatalf("post 3 24h views %v (%s), want 996 from the first 24 hours, not the 1400 read at 25h", v, status)
		}
	})

	t.Run("the first pass downloads the Studio ZIP into account totals", func(t *testing.T) {
		exp := res.Record.Sources[1]
		if exp.Source != tiktok.ExportSource || len(exp.Archived) != 1 || !strings.HasPrefix(exp.Archived[0], "raw/tiktokexport/2026-01-13/") {
			t.Fatalf("export source %+v", exp)
		}
		rows := query(t, data, `SELECT metric, value, from_day, source FROM account_totals WHERE metric IN ('views', 'net_follows', 'live_views', 'live_average_watch_duration') AND from_day IN ('2026-01-09', '2026-01-10', '2026-01-12') ORDER BY metric, from_day`)
		var got []string
		for rows.Next() {
			var m, from, src string
			var v float64
			if err := rows.Scan(&m, &v, &from, &src); err != nil {
				t.Fatal(err)
			}
			got = append(got, m+" "+from+" "+strconv.FormatFloat(v, 'f', -1, 64)+" "+src)
		}
		want := "live_average_watch_duration 2026-01-10 72 studio_export,live_views 2026-01-10 640 studio_export,net_follows 2026-01-09 0 studio_export,net_follows 2026-01-10 7 studio_export,net_follows 2026-01-12 4 studio_export,views 2026-01-09 2550 studio_export,views 2026-01-10 2700 studio_export,views 2026-01-12 3000 studio_export"
		if strings.Join(got, ",") != want {
			t.Fatalf("account totals\n got %s\nwant %s", strings.Join(got, ","), want)
		}
	})

	t.Run("no cookie value or auth header reaches a Raw read, the store, store.sql or the pass result", func(t *testing.T) {
		if s.Browser.SecretsReturned == 0 {
			t.Fatal("the fake Studio returned no cookie or token header, so this proves nothing")
		}
		for _, secret := range []string{studiofake.SessionValue, studiofake.TokenValue, studiofake.TokenHeader} {
			if strings.Contains(fmt.Sprintf("%+v", res), secret) {
				t.Errorf("the pass result holds %q", secret)
			}
		}
		db, err := store.OpenRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := store.WriteDump(db, data, false); err != nil {
			t.Fatal(err)
		}
		_ = db.Close()
		err = filepath.WalkDir(data, func(path string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, secret := range []string{studiofake.SessionValue, studiofake.TokenValue, studiofake.TokenHeader} {
				if strings.Contains(string(b), secret) {
					t.Errorf("%s holds %q", path, secret)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func TestLoggedOut(t *testing.T) {
	for _, c := range []struct {
		name, fixture, why string
	}{
		{"a login redirect", `{"session_cookie_expires": "2026-07-01T00:00:00Z", "logged_out": "redirect", "handle": "made.up.creator"}`, "Studio sent the browser to its login page"},
		{"a logged-out API answer", `{"session_cookie_expires": "2026-07-01T00:00:00Z", "logged_out": "api", "handle": "made.up.creator"}`, "Studio answered that nobody is logged in"},
		{"an expired session cookie", `{"session_cookie_expires": "2026-01-10T08:00:00Z", "handle": "made.up.creator"}`, "the session cookie expired on 2026-01-10"},
		{"no session cookie", `{"handle": "made.up.creator"}`, "the browser has no TikTok session cookie"},
	} {
		t.Run(c.name+" skips TikTok with log in to TikTok again", func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "studio.json"), []byte(c.fixture), 0o644); err != nil {
				t.Fatal(err)
			}
			s := startStudio(t, dir)
			data := t.TempDir()
			res := runPass(t, data, collectors(s, data), passTime)
			for _, src := range res.Record.Sources {
				want := tiktok.LoginAgain + " (" + c.why + ")"
				if src.Status != "skipped" || src.Reason != want {
					t.Errorf("%s: %s %q, want skipped %q", src.Source, src.Status, src.Reason, want)
				}
			}
			if _, err := os.Stat(filepath.Join(data, "raw")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("a logged-out pass archived something: %v", err)
			}
		})
	}

	t.Run("the testdata fixtures skip the same way", func(t *testing.T) {
		for dir, why := range map[string]string{"../../testdata/tiktok/logged-out": "login page", "../../testdata/tiktok/expired": "expired"} {
			s := startStudio(t, dir)
			_, err := tiktok.New(s.Browser, s.URL, s.Handle).List(passTime)
			var skip *pass.SkipError
			if !errors.As(err, &skip) || !strings.HasPrefix(skip.Reason, tiktok.LoginAgain) || !strings.Contains(skip.Reason, why) {
				t.Errorf("%s: %v", dir, err)
			}
		}
	})
}

func TestReadsOnlyStudioLinks(t *testing.T) {
	s := startStudio(t, studioDir)
	published := passTime.AddDate(0, 0, -8)
	res, err := tiktok.New(s.Browser, s.URL, s.Handle).Read(passTime, []pass.Due{
		{Post: content.Post{ID: "t01-A1-tiktok", Platform: content.TikTok, URL: "https://example.com/tiktok/a1", Published: &published}},
	})
	if err != nil || len(res.Body) != 0 {
		t.Fatalf("a link with no TikTok video id was read: %v %s", err, res.Body)
	}
	if got := tiktok.PostID(post1 + "/"); got != "7450000000000000001" {
		t.Fatalf("PostID = %q", got)
	}
}

func TestParseRejects(t *testing.T) {
	for name, body := range map[string]string{
		"a failed insight":     `{"at": "2026-01-13T18:00:00-08:00", "reads": [{"url": "` + post1 + `", "insight": {"status_code": 5}}]}`,
		"a rate above 1":       `{"at": "2026-01-13T18:00:00-08:00", "reads": [{"url": "` + post1 + `", "insight": {"status_code": 0, "video_finish_rate": {"value": 21.4}}}]}`,
		"a negative count":     `{"at": "2026-01-13T18:00:00-08:00", "reads": [{"url": "` + post1 + `", "insight": {"status_code": 0, "video_info": {"statistics": {"play_count": -1}}}}]}`,
		"another video's data": `{"at": "2026-01-13T18:00:00-08:00", "reads": [{"url": "` + post1 + `", "insight": {"status_code": 0, "video_info": {"aweme_id": "7450000000000000002", "statistics": {"play_count": 1}}}}]}`,
		"an unknown key":       `{"at": "2026-01-13T18:00:00-08:00", "cookies": "x"}`,
		"a list with no owner": `{"at": "2026-01-13T18:00:00-08:00", "list": {"status_code": 0, "item_list": [{"item_id": "1"}]}}`,
	} {
		if _, err := raw.Parse(tiktok.Source, []byte(body), "raw/tiktok/2026-01-13/180000-insight.json"); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestOneBadPostDoesNotBlockTheRest(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"studio.json", "list.json", "list-2.json", "list-3.json", "list-requests.json", "insight/7450000000000000001.json"} {
		copyFile(t, filepath.Join(studioDir, name), filepath.Join(dir, name))
	}
	bad := map[string]string{
		"7450000000000000002": `{"status_code": 0, "video_info": {"aweme_id": "7450000000000000001", "statistics": {"play_count": 99}}}`,
		"7450000000000000003": `{"status_code": 0, "video_finish_rate": {"value": 19}}`,
	}
	for id, body := range bad {
		if err := os.WriteFile(filepath.Join(dir, "insight", id+".json"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s := startStudio(t, dir)
	data := t.TempDir()
	src := runPass(t, data, []pass.Collector{tiktok.New(s.Browser, s.URL, s.Handle)}, passTime).Record.Sources[0]
	if src.Status != "read" || src.Reads != 2 || len(src.Archived) != 2 {
		t.Fatalf("tiktok %+v; want post 1 read and the two bad insights passed over", src)
	}
	b, err := os.ReadFile(filepath.Join(data, src.Archived[1]))
	if err != nil || strings.Contains(string(b), "7450000000000000002") || strings.Contains(string(b), "7450000000000000003") {
		t.Fatalf("a bad insight was archived (%v):\n%s", err, b)
	}

	t.Run("when no insight can be read the source fails and says why", func(t *testing.T) {
		if err := os.Remove(filepath.Join(dir, "insight", "7450000000000000001.json")); err != nil {
			t.Fatal(err)
		}
		src := runPass(t, t.TempDir(), []pass.Collector{tiktok.New(s.Browser, s.URL, s.Handle)}, passTime).Record.Sources[0]
		if src.Status != "skipped" || !strings.Contains(src.Reason, "no Post's insight could be read") || !strings.Contains(src.Reason, "the insight is for video 7450000000000000001, not this Post") {
			t.Fatalf("tiktok %+v", src)
		}
	})
}

func writeStudio(t *testing.T, files map[string]string) *studiofake.Studio {
	t.Helper()
	dir := t.TempDir()
	files["studio.json"] = `{"session_cookie_expires": "2026-07-01T00:00:00Z", "handle": "made.up.creator"}`
	for name, body := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return startStudio(t, dir)
}

func TestStringsOrNumbers(t *testing.T) {
	s := writeStudio(t, map[string]string{
		"list.json": `{"status_code": "0", "cursor": "4", "has_more": false, "item_list": [
			{"item_id": "7450000000000000001", "create_time": "1767662000", "post_time": "1767662400"},
			{"item_id": 7450000000000000002, "create_time": 1767748800},
			{"item_id": {"nested": true}, "create_time": "1767748800"},
			{"item_id": "7450000000000000009", "create_time": "yesterday"}]}`,
		"insight/7450000000000000001.json": `{"status_code": "0", "video_info": {"aweme_id": 7450000000000000001, "statistics": {"play_count": "12,000", "digg_count": 840, "comment_count": "lots", "share_count": null}},
			"video_finish_rate": {"value": "0.214"}, "video_retention": {"value": [{"second": "3", "rate": "0.62"}]}}`,
	})
	data := t.TempDir()
	src := runPass(t, data, []pass.Collector{tiktok.New(s.Browser, s.URL, s.Handle)}, passTime).Record.Sources[0]
	if src.Status != "read" || src.Listed != 3 || src.Reads != 1 {
		t.Fatalf("tiktok %+v; want 3 Posts listed (the item with no usable id passed over) and post 1 read", src)
	}
	rows := query(t, data, `SELECT url, quote(published_at) FROM posts ORDER BY url`)
	var got []string
	for rows.Next() {
		var u, p string
		if err := rows.Scan(&u, &p); err != nil {
			t.Fatal(err)
		}
		got = append(got, u[strings.LastIndex(u, "/")+1:]+" "+p)
	}
	want := "7450000000000000001 '2026-01-06T01:20:00Z',7450000000000000002 '2026-01-07T01:20:00Z',7450000000000000009 NULL"
	if strings.Join(got, ",") != want {
		t.Fatalf("posts %s\nwant  %s", strings.Join(got, ","), want)
	}
	for metric, want := range map[string]string{"views": "12000", "likes": "840", "completion_percent": "21.4", "three_second_hold_percent": "62", "comments": "", "shares": ""} {
		v, _ := number(t, data, post1, "7d", metric)
		if (want == "") != (v == nil) || (v != nil && strconv.FormatFloat(*v, 'f', -1, 64) != want) {
			t.Errorf("7d %s = %v, want %q (a value that is not a number stays missing)", metric, v, want)
		}
	}
}

func TestUnreadableResponseIsKept(t *testing.T) {
	list := `{"status_code": 0, "cursor": 1, "has_more": false, "item_list": {"item_id": "7450000000000000001"}}`
	s := writeStudio(t, map[string]string{"list.json": list})
	data := t.TempDir()
	src := runPass(t, data, []pass.Collector{tiktok.New(s.Browser, s.URL, s.Handle)}, passTime).Record.Sources[0]
	kept := "_damaged/raw/tiktok/2026-01-13/180000-list.json"
	if src.Status != "skipped" || !strings.Contains(src.Reason, "cannot unmarshal object") || !strings.Contains(src.Reason, "kept, unread, in "+kept) {
		t.Fatalf("tiktok %+v", src)
	}
	b, err := os.ReadFile(filepath.Join(data, kept))
	if err != nil || !strings.Contains(string(b), list) {
		t.Fatalf("the response was not kept as it arrived (%v):\n%s", err, b)
	}
	if _, err := os.Stat(filepath.Join(data, "raw", "tiktok")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an unreadable response landed in raw/, which the rebuild reads: %v", err)
	}
}

func TestNoHandle(t *testing.T) {
	s := startStudio(t, studioDir)
	_, err := tiktok.New(s.Browser, s.URL, "").List(passTime)
	var skip *pass.SkipError
	if !errors.As(err, &skip) || !strings.Contains(skip.Reason, "set TIKTOK_HANDLE in .env") {
		t.Fatalf("List with no handle: %v", err)
	}
}

func TestListPages(t *testing.T) {
	s := startStudio(t, studioDir)
	r, err := tiktok.New(s.Browser, s.URL, "@made.up.creator").List(passTime)
	if err != nil {
		t.Fatal(err)
	}
	c, err := raw.Parse(tiktok.Source, r.Body, "raw/tiktok/2026-01-13/180000-list.json")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, l := range c.Listed {
		got[l.URL] = l.PublishedAt.Format(time.RFC3339)
	}
	if len(c.Listed) != 8 || len(got) != 8 {
		t.Fatalf("listed %d Posts (%d distinct), want the 4 old published from response 1 and 4 from response 2", len(c.Listed), len(got))
	}
	for link, want := range map[string]string{
		post4: "2026-01-14T01:45:00Z", post3: "2026-01-13T01:00:00Z", post2: "2026-01-07T01:00:00Z", post1: "2026-01-06T01:20:00Z",
		"https://www.tiktok.com/@made.up.creator/video/7440000000000000000": "2025-10-01T17:00:00Z",
	} {
		if got[link] != want {
			t.Errorf("%s published %q, want %q (post_time)", link, got[link], want)
		}
	}
	for link := range got {
		if strings.Contains(link, "/74600") || strings.HasSuffix(link, "7450000000000000005") {
			t.Errorf("%s was listed; it is scheduled ahead or in review", link)
		}
	}
	if !strings.Contains(string(r.Body), `"pages": [`) || strings.Count(string(r.Body), `"status_code": 0`) != 3 {
		t.Fatalf("the archive does not hold all three responses as they arrived:\n%.300s", r.Body)
	}
}

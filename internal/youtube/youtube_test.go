package youtube_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/fakeyoutube"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
	"github.com/darrelldoesdevops/content-analytics/internal/youtube"
)

const fixtures = "../../testdata/pass/youtube"

var (
	firstPass  = time.Date(2026, 1, 13, 18, 0, 0, 0, content.Pacific)
	secondPass = time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)
)

type world struct {
	root, data string
	server     *fakeyoutube.Server
	clock      time.Time
	db         *sql.DB
	collector  *youtube.Collector
	log        bytes.Buffer
}

func newWorld(t *testing.T, fixtureDir string) *world {
	t.Helper()
	w := &world{root: t.TempDir()}
	w.data = filepath.Join(w.root, "data")
	if err := fakeyoutube.WriteCredentials(w.root); err != nil {
		t.Fatal(err)
	}
	w.server = fakeyoutube.Start(fixtureDir, func() time.Time { return w.clock })
	t.Cleanup(w.server.Close)
	c, err := youtube.New(w.root)
	if err != nil || c == nil {
		t.Fatalf("New: %v %v", c, err)
	}
	c.TokenURL, c.DataURL, c.AnalyticsURL = w.server.TokenURL(), w.server.DataURL(), w.server.AnalyticsURL()
	c.Typed = youtube.TypedIn(w.data)
	c.Log = &w.log
	w.collector = c
	db, err := store.OpenRecord(w.data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	w.db = db
	return w
}

func (w *world) pass(t *testing.T, at time.Time) runs.Source {
	t.Helper()
	w.clock = at
	res, err := pass.Run(w.db, w.data, []pass.Collector{w.collector}, func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Attempts) != 1 {
		t.Fatalf("attempts %+v", res.Attempts)
	}
	return res.Attempts[0].Source
}

type obs struct {
	status string
	value  sql.NullFloat64
	kind   sql.NullString
	source sql.NullString
	asOf   sql.NullString
}

func (w *world) observation(t *testing.T, post, checkIn, metric string) obs {
	t.Helper()
	var o obs
	if err := w.db.QueryRow(`SELECT status, value, kind, source, as_of FROM observations WHERE post_id = ? AND check_in = ? AND metric = ?`,
		post, checkIn, metric).Scan(&o.status, &o.value, &o.kind, &o.source, &o.asOf); err != nil {
		t.Fatalf("%s %s %s: %v", post, checkIn, metric, err)
	}
	return o
}

func (o obs) is(value float64, kind, asOf string) bool {
	return o.status == "read" && o.value.Valid && o.value.Float64 == value && o.kind.String == kind && o.source.String == "api" && (asOf == "" || o.asOf.String == asOf)
}

func TestCollector(t *testing.T) {
	w := newWorld(t, fixtures)

	first := w.pass(t, firstPass)
	if first.Status != runs.Read || first.Listed != 4 || len(first.NewPosts) != 4 || len(first.Due) != 3 || first.Reads != 5 || len(first.Archived) != 2 {
		t.Fatalf("first pass %+v", first)
	}

	t.Run("lists the uploads with their link, publish time and type", func(t *testing.T) {
		rows, err := w.db.Query(`SELECT id, url, published_at, quote(post_type) FROM posts ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		var got []string
		for rows.Next() {
			var id, url, published, typ string
			if err := rows.Scan(&id, &url, &published, &typ); err != nil {
				t.Fatal(err)
			}
			got = append(got, strings.Join([]string{id, url, published, typ}, " "))
		}
		want := []string{
			"youtubeLive0000003-youtube https://www.youtube.com/watch?v=Live0000003 2026-01-08T03:00:00Z 'live'",
			"youtubeLong0000002-youtube https://www.youtube.com/watch?v=Long0000002 2026-01-06T18:00:00Z 'long_form'",
			"youtubeShrt0000001-youtube https://www.youtube.com/watch?v=Shrt0000001 2026-01-06T01:00:00Z 'short'",
			"youtubeShrt0000004-youtube https://www.youtube.com/watch?v=Shrt0000004 2026-01-12T17:00:00Z 'short'",
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("posts:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("polls views, likes and comments for due 7d Check-ins", func(t *testing.T) {
		if o := w.observation(t, "youtubeShrt0000001-youtube", "7d", "likes"); !o.is(96, "poll", "2026-01-14T02:00:00Z") {
			t.Fatalf("Shrt0000001 7d likes %+v", o)
		}
		if o := w.observation(t, "youtubeLong0000002-youtube", "7d", "views"); !o.is(830, "poll", "") {
			t.Fatalf("Long0000002 7d views %+v", o)
		}
	})

	t.Run("24h views come from daily history, publish day through the day the Check-in falls on", func(t *testing.T) {
		if o := w.observation(t, "youtubeShrt0000001-youtube", "24h", "views"); !o.is(900+640, "daily", "2026-01-07T08:00:00Z") {
			t.Fatalf("Shrt0000001 24h views %+v", o)
		}
		if o := w.observation(t, "youtubeShrt0000004-youtube", "24h", "views"); o.status != "not_yet_read" || o.value.Valid {
			t.Fatalf("Shrt0000004's history has not arrived, yet 24h views %+v", o)
		}
	})

	t.Run("daily totals not yet arrived stay missing", func(t *testing.T) {
		if o := w.observation(t, "youtubeShrt0000001-youtube", "7d", "engaged_views"); o.status != "not_yet_read" || o.value.Valid {
			t.Fatalf("Shrt0000001 7d engaged_views %+v", o)
		}
	})

	t.Run("reads the account's daily totals", func(t *testing.T) {
		var n int
		var views, minutes, net float64
		if err := w.db.QueryRow(`SELECT count(*) FROM account_totals WHERE platform = 'youtube' AND from_day = through_day`).Scan(&n); err != nil || n != 3*12 {
			t.Fatalf("%d one-day account totals (%v), want 3 metrics for Dec 30..Jan 10", n, err)
		}
		if err := w.db.QueryRow(`SELECT
			(SELECT value FROM account_totals WHERE metric = 'views' AND from_day = '2026-01-10'),
			(SELECT value FROM account_totals WHERE metric = 'watch_minutes' AND from_day = '2026-01-10'),
			(SELECT value FROM account_totals WHERE metric = 'net_follows' AND from_day = '2026-01-10')`).Scan(&views, &minutes, &net); err != nil {
			t.Fatal(err)
		}
		if views != 1500+37*13 || minutes != 2100+41*13 || net != float64(6+13%4-(2+13%3)) {
			t.Fatalf("Jan 10: views %v, watch minutes %v, net follows %v", views, minutes, net)
		}
	})

	second := w.pass(t, secondPass)
	if second.Status != runs.Read || second.Listed != 4 || len(second.NewPosts) != 0 || len(second.Due) != 1 || second.Reads != 8 {
		t.Fatalf("second pass %+v", second)
	}

	t.Run("daily totals fill in on a later pass once every day has arrived", func(t *testing.T) {
		if o := w.observation(t, "youtubeShrt0000001-youtube", "7d", "engaged_views"); !o.is(720+512+328+240+176+128+96+80, "daily", "2026-01-13T08:00:00Z") {
			t.Fatalf("Shrt0000001 7d engaged_views %+v", o)
		}
		if o := w.observation(t, "youtubeShrt0000001-youtube", "7d", "follows_attributed"); !o.is(9+6+4+3+2+1+1+1, "daily", "") {
			t.Fatalf("Shrt0000001 7d follows_attributed %+v", o)
		}
		if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "views"); !o.is(400+120+60+40+30+25+20+18, "daily", "2026-01-15T08:00:00Z") {
			t.Fatalf("Live0000003 7d views %+v", o)
		}
		if o := w.observation(t, "youtubeShrt0000004-youtube", "24h", "views"); !o.is(1200+800, "daily", "2026-01-14T08:00:00Z") {
			t.Fatalf("Shrt0000004 24h views %+v", o)
		}
	})

	t.Run("averages over the days are weighted by each day's views", func(t *testing.T) {
		b, err := os.ReadFile(filepath.Join(fixtures, "video-days-Shrt0000001.json"))
		if err != nil {
			t.Fatal(err)
		}
		var report struct{ Rows [][]any }
		if err := json.Unmarshal(b, &report); err != nil {
			t.Fatal(err)
		}
		var sum, weighted float64
		for _, row := range report.Rows {
			if row[0].(string) <= "2026-01-12" {
				sum += row[1].(float64)
				weighted += row[1].(float64) * row[4].(float64)
			}
		}
		want := math.Round(weighted/sum*100) / 100
		if o := w.observation(t, "youtubeShrt0000001-youtube", "7d", "average_watch_seconds"); !o.is(want, "daily", "") {
			t.Fatalf("Shrt0000001 7d average_watch_seconds %+v, want %v", o, want)
		}
	})

	t.Run("a video's day with no row counts as 0 once the account report has that day", func(t *testing.T) {
		for _, c := range []struct {
			metric string
			value  float64
		}{{"engaged_views", 120 + 168 + 128 + 56 + 48 + 40 + 32}, {"shares", 3 + 5 + 4 + 1 + 1 + 1 + 1}} {
			if o := w.observation(t, "youtubeLong0000002-youtube", "7d", c.metric); !o.is(c.value, "daily", "2026-01-14T08:00:00Z") {
				t.Errorf("Long0000002 7d %s %+v, want %v with 2026-01-09 as 0", c.metric, o, c.value)
			}
		}
		if o := w.observation(t, "youtubeLong0000002-youtube", "7d", "views"); !o.is(830, "poll", "") {
			t.Errorf("Long0000002 7d views %+v, want the earlier poll", o)
		}
	})

	t.Run("a Post's type is asked for once", func(t *testing.T) {
		for path, want := range map[string]int{"raw/youtube/2026-01-13/180000-list.json": 4, "raw/youtube/2026-01-20/090000-list.json": 0} {
			if got := typeReports(t, filepath.Join(w.data, path)); got != want {
				t.Errorf("%s holds %d type reports, want %d", path, got, want)
			}
		}
	})

	t.Run("every Analytics query matches a documented report", func(t *testing.T) {
		if w.log.Len() != 0 {
			t.Fatalf("reports failed:\n%s", w.log.String())
		}
	})

	t.Run("the refreshed token goes only to .yt-token.json", func(t *testing.T) {
		issued := w.server.Issued()
		if len(issued) != 2 {
			t.Fatalf("issued %d access tokens, want one per pass", len(issued))
		}
		b, err := os.ReadFile(filepath.Join(w.root, ".yt-token.json"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(b, []byte(issued[1])) || !bytes.Contains(b, []byte(fakeyoutube.RefreshToken)) {
			t.Fatalf(".yt-token.json lacks the new access token or lost the refresh token:\n%s", b)
		}
		info, err := os.Stat(filepath.Join(w.root, ".yt-token.json"))
		if err != nil || info.Mode().Perm() != 0o600 {
			t.Fatalf(".yt-token.json mode %v (%v), want 0600", info.Mode().Perm(), err)
		}
		secrets := append([]string{fakeyoutube.RefreshToken, fakeyoutube.ClientSecret, "made-up-stale-access", "Authorization", "Bearer"}, issued...)
		err = filepath.WalkDir(w.data, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			if strings.HasPrefix(d.Name(), ".yt-token") || strings.HasPrefix(d.Name(), "client_secret") {
				t.Errorf("credential file %s under data/", path)
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			for _, s := range secrets {
				if bytes.Contains(b, []byte(s)) {
					t.Errorf("%s holds %q", path, s)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	})
}

func typeReports(t *testing.T, path string) int {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var archived struct {
		Types []json.RawMessage `json:"types"`
	}
	if err := json.Unmarshal(b, &archived); err != nil {
		t.Fatal(err)
	}
	return len(archived.Types)
}

func TestOldUploadsGetTheirType(t *testing.T) {
	w := newWorld(t, fixtures)
	w.pass(t, time.Date(2026, 9, 1, 9, 0, 0, 0, content.Pacific))
	var n int
	if err := w.db.QueryRow(`SELECT count(*) FROM posts WHERE post_type IS NOT NULL`).Scan(&n); err != nil || n != 4 {
		t.Fatalf("%d of 4 uploads from January have a type in September (%v)", n, err)
	}
}

func TestRefusedReport(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(fixtures)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "fake.json"), []byte(`{"unsupported": ["creatorContentType"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	w := newWorld(t, dir)
	s := w.pass(t, firstPass)
	if s.Status != runs.Read || s.Listed != 4 || s.Reads != 5 {
		t.Fatalf("a refused types report stopped the rest of YouTube: %+v", s)
	}

	t.Run("only that report's numbers are missing", func(t *testing.T) {
		var n int
		if err := w.db.QueryRow(`SELECT count(*) FROM posts WHERE post_type IS NOT NULL`).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%d Posts have a type although the types report was refused (%v)", n, err)
		}
		if o := w.observation(t, "youtubeShrt0000001-youtube", "24h", "views"); !o.is(900+640, "daily", "") {
			t.Fatalf("Shrt0000001 24h views %+v", o)
		}
		if err := w.db.QueryRow(`SELECT count(*) FROM account_totals`).Scan(&n); err != nil || n == 0 {
			t.Fatalf("%d account totals (%v)", n, err)
		}
	})

	t.Run("the log and the archive name the report, never a credential", func(t *testing.T) {
		const want = "youtube: the Analytics report dimensions=creatorContentType metrics=views failed, so its numbers are not read this pass: /reports: HTTP 400 The query is not supported."
		if !strings.HasPrefix(w.log.String(), want) || strings.Count(w.log.String(), "\n") != 1 {
			t.Fatalf("log:\n%s\nwant one line starting %q", w.log.String(), want)
		}
		for _, secret := range append([]string{fakeyoutube.RefreshToken, fakeyoutube.ClientSecret, "Bearer", "Authorization"}, w.server.Issued()...) {
			if strings.Contains(w.log.String(), secret) {
				t.Fatalf("log holds %q", secret)
			}
		}
		b, err := os.ReadFile(filepath.Join(w.data, "raw/youtube/2026-01-13/180000-list.json"))
		if err != nil {
			t.Fatal(err)
		}
		var archived struct {
			Types    []json.RawMessage `json:"types"`
			Failures []struct {
				Report string `json:"report"`
			} `json:"failures"`
		}
		if err := json.Unmarshal(b, &archived); err != nil {
			t.Fatal(err)
		}
		if len(archived.Types) != 0 || len(archived.Failures) != 1 || archived.Failures[0].Report != "dimensions=creatorContentType metrics=views" {
			t.Fatalf("archived %d types reports and failures %+v", len(archived.Types), archived.Failures)
		}
	})
}

func TestSkips(t *testing.T) {
	t.Run("a revoked token skips YouTube with log in to YouTube again", func(t *testing.T) {
		w := newWorld(t, "../../testdata/pass/youtube-revoked")
		before, err := os.ReadFile(filepath.Join(w.root, ".yt-token.json"))
		if err != nil {
			t.Fatal(err)
		}
		s := w.pass(t, firstPass)
		if s.Status != runs.Skipped || s.Reason != "log in to YouTube again" {
			t.Fatalf("source %+v", s)
		}
		var reason string
		if err := w.db.QueryRow(`SELECT reason FROM run_records WHERE source = 'youtube' AND status = 'skipped'`).Scan(&reason); err != nil || reason != "log in to YouTube again" {
			t.Fatalf("run record reason %q (%v)", reason, err)
		}
		after, err := os.ReadFile(filepath.Join(w.root, ".yt-token.json"))
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("a failed refresh changed .yt-token.json (%v)", err)
		}
	})

	t.Run("a missing token skips YouTube and names the file", func(t *testing.T) {
		w := newWorld(t, fixtures)
		if err := os.Remove(filepath.Join(w.root, ".yt-token.json")); err != nil {
			t.Fatal(err)
		}
		s := w.pass(t, firstPass)
		if s.Status != runs.Skipped || !strings.HasPrefix(s.Reason, "log in to YouTube again") || !strings.Contains(s.Reason, ".yt-token.json") {
			t.Fatalf("source %+v", s)
		}
	})

	t.Run("a token endpoint that fails skips YouTube without echoing the credentials", func(t *testing.T) {
		w := newWorld(t, fixtures)
		w.collector.TokenURL = w.server.URL + "/nowhere"
		s := w.pass(t, firstPass)
		if s.Status != runs.Skipped || !strings.HasPrefix(s.Reason, "failed: ") {
			t.Fatalf("source %+v", s)
		}
		for _, secret := range []string{fakeyoutube.RefreshToken, fakeyoutube.ClientSecret} {
			if strings.Contains(s.Reason, secret) {
				t.Fatalf("reason %q holds a credential", s.Reason)
			}
		}
	})

	t.Run("an access token the API refuses skips YouTube with log in to YouTube again", func(t *testing.T) {
		w := newWorld(t, fixtures)
		other := fakeyoutube.Start(fixtures, func() time.Time { return firstPass })
		defer other.Close()
		w.collector.DataURL = other.DataURL()
		s := w.pass(t, firstPass)
		if s.Status != runs.Skipped || s.Reason != "log in to YouTube again" {
			t.Fatalf("source %+v", s)
		}
	})

	t.Run("no client secret means no YouTube collector", func(t *testing.T) {
		c, err := youtube.New(t.TempDir())
		if err != nil || c != nil {
			t.Fatalf("New with no client_secret*.json: %v %v", c, err)
		}
	})
}

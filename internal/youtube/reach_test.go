package youtube_test

import (
	"bytes"
	"database/sql"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/fakeyoutube"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
	"github.com/darrelldoesdevops/content-analytics/internal/youtube"
)

const reachFixtures = "../../testdata/pass/youtube-reach"

var (
	firstReach  = time.Date(2026, 1, 14, 9, 0, 0, 0, content.Pacific)
	secondReach = time.Date(2026, 1, 17, 9, 0, 0, 0, content.Pacific)
)

func reachWorld(t *testing.T, dir string) *world {
	t.Helper()
	w := newWorld(t, dir)
	w.collector.ReportingURL = w.server.ReportingURL()
	w.collector.KeptReach = youtube.KeptReachIn(w.data)
	return w
}

func reachRecord(t *testing.T, db *sql.DB) string {
	t.Helper()
	var s string
	if err := db.QueryRow(`SELECT group_concat(line, char(10)) FROM (SELECT r.report_id || ' ' || r.start_time || ' ' || r.create_time || ' ' || COALESCE(w.day || ' ' || w.video_id || ' ' || w.traffic_source_type || ' ' || w.impressions || ' ' || w.ctr, '') AS line
		FROM youtube_reach_reports r LEFT JOIN youtube_reach_rows w USING (report_id) ORDER BY r.report_id, w.id)`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestReachJobIsCreatedOnlyWhenMissing(t *testing.T) {
	w := reachWorld(t, fixtures)
	w.pass(t, firstPass)
	w.pass(t, secondPass)
	if got := w.server.Created(); got != 1 || w.log.Len() != 0 {
		t.Fatalf("created reach jobs %v, want one on the first pass and none after; log:\n%s", got, w.log.String())
	}
	listed := reachWorld(t, reachFixtures)
	listed.pass(t, firstReach)
	if got := listed.server.Created(); got != 0 {
		t.Fatalf("created %v although the channel already has a reach job", got)
	}
}

func TestReach(t *testing.T) {
	w := reachWorld(t, reachFixtures)
	if s := w.pass(t, firstReach); s.Status != runs.Read || s.Listed != 2 || len(w.server.Downloads()) != 8 {
		t.Fatalf("first pass %+v downloaded %v, want the 8 reports created by then", s, w.server.Downloads())
	}

	t.Run("each kept file is a record row, an empty one too, read by its header in either date format", func(t *testing.T) {
		got := strings.Split(reachRecord(t, w.db), "\n")
		for _, want := range []string{
			"madeUpReach0105 2026-01-05T08:00:00Z 2026-01-06T20:00:00Z 2026-01-05  3 50 0.04",
			"madeUpReach0107 2026-01-07T08:00:00Z 2026-01-08T20:00:00Z 2026-01-07 Rch00000001 5 200 0.03",
			"madeUpReach0106 2026-01-06T08:00:00Z 2026-01-07T20:00:00Z ",
		} {
			if len(got) != 11 || !slices.Contains(got, want) {
				t.Fatalf("record lacks %q or has not 6 rows and 5 empty files:\n%s", want, strings.Join(got, "\n"))
			}
		}
	})

	w.pass(t, secondReach)

	t.Run("a kept report is never downloaded again", func(t *testing.T) {
		got := w.server.Downloads()
		if len(got) != 11 || !slices.Equal(got[8:], []string{"madeUpReach0113", "madeUpReach0115", "madeUpReach0107b"}) {
			t.Fatalf("downloads %v, want the 8 kept, then only 0113, 0115 and the 0107 backfill", got)
		}
	})

	t.Run("ca rebuild gives the same record rows", func(t *testing.T) {
		data := t.TempDir()
		if err := os.CopyFS(filepath.Join(data, "raw"), os.DirFS(filepath.Join(w.data, "raw"))); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Rebuild(data); err != nil {
			t.Fatal(err)
		}
		db, err := store.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		if got, want := reachRecord(t, db), reachRecord(t, w.db); got != want {
			t.Fatalf("rebuilt:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("no token in the archive", func(t *testing.T) {
		secrets := append([]string{fakeyoutube.RefreshToken, fakeyoutube.ClientSecret, "Authorization", "Bearer"}, w.server.Issued()...)
		files, _ := filepath.Glob(filepath.Join(w.data, "raw", "youtube", "*", "*"))
		for _, path := range files {
			b, err := os.ReadFile(path)
			for _, s := range secrets {
				if err != nil || bytes.Contains(b, []byte(s)) {
					t.Errorf("%s holds %q (%v)", path, s, err)
				}
			}
		}
	})
}

func TestReachFailureKeepsTheRest(t *testing.T) {
	w := reachWorld(t, reachFixtures)
	w.collector.ReportingURL = w.server.URL + "/nowhere"
	if s := w.pass(t, firstReach); s.Status != runs.Read || s.Listed != 2 {
		t.Fatalf("a failed reach report stopped the rest of YouTube: %+v", s)
	}
	if !strings.HasPrefix(w.log.String(), "youtube: the Reporting API report channel_reach_combined_a1 failed, so its numbers are not read this pass: ") || strings.Count(w.log.String(), "\n") != 1 {
		t.Fatalf("log:\n%s", w.log.String())
	}
}

func TestFakeReportingRefuses(t *testing.T) {
	w := reachWorld(t, reachFixtures)
	w.pass(t, firstReach)
	api, media := w.server.ReportingURL(), w.server.ReportingURL()+"/media/jobs/madeUpReachJob/reports/madeUpReach0105?alt=media"
	for _, c := range []struct {
		name, method, url, body string
		status                  int
		says                    string
	}{
		{"the reach type, already a job", http.MethodPost, api + "/jobs", `{"reportTypeId":"channel_reach_combined_a1","name":"x"}`, http.StatusConflict, "ALREADY_EXISTS"},
		{"a near-miss report type", http.MethodPost, api + "/jobs", `{"reportTypeId":"channel_reach_combined_a2","name":"x"}`, http.StatusBadRequest, "The query is not supported"},
		{"an undocumented reports.list parameter", http.MethodGet, api + "/jobs/madeUpReachJob/reports?reportTypeId=x", "", http.StatusBadRequest, "The query is not supported"},
		{"an unknown job", http.MethodGet, api + "/jobs/madeUpNoSuchJob/reports", "", http.StatusNotFound, "NOT_FOUND"},
		{"a report not yet created", http.MethodGet, api + "/media/jobs/madeUpReachJob/reports/madeUpReach0113", "", http.StatusNotFound, "NOT_FOUND"},
		{"a download without Authorization", http.MethodGet, media, "", http.StatusUnauthorized, "authError"},
	} {
		req, err := http.NewRequest(c.method, c.url, strings.NewReader(c.body))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(c.name, "without Authorization") {
			req.Header.Set("Authorization", "Bearer "+w.server.Issued()[0])
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		b, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err != nil || res.StatusCode != c.status || !bytes.Contains(b, []byte(c.says)) {
			t.Errorf("%s: HTTP %d %s (%v), want %d saying %q", c.name, res.StatusCode, b, err, c.status, c.says)
		}
	}
}

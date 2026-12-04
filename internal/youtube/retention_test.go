package youtube_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
	"github.com/darrelldoesdevops/content-analytics/internal/youtube"
)

func curveRows(t *testing.T, db *sql.DB, where string, args ...any) []string {
	t.Helper()
	rows, err := db.Query(`SELECT post_id, check_in, elapsed_ratio, audience_watch_ratio, quote(relative_retention_performance), as_of, read_at, raw_path
		FROM retention_curves `+where+` ORDER BY post_id, check_in, elapsed_ratio`, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var post, checkIn, relative, asOf, readAt, rawPath string
		var elapsed, watch float64
		if err := rows.Scan(&post, &checkIn, &elapsed, &watch, &relative, &asOf, &readAt, &rawPath); err != nil {
			t.Fatal(err)
		}
		out = append(out, fmt.Sprintf("%s %s %v %v %s %s %s %s", post, checkIn, elapsed, watch, relative, asOf, readAt, rawPath))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func archivedRetention(t *testing.T, path string) []string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var archived struct {
		Retention []struct {
			Video   string `json:"video"`
			CheckIn string `json:"check_in"`
		} `json:"retention"`
	}
	if err := json.Unmarshal(b, &archived); err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, r := range archived.Retention {
		out = append(out, r.Video+" "+r.CheckIn)
	}
	slices.Sort(out)
	return out
}

func TestRetentionCurves(t *testing.T) {
	w := newWorld(t, fixtures)
	w.collector.Curved = youtube.CurvedIn(w.data)

	w.pass(t, firstPass)
	t.Run("a curve whose days have not all arrived is neither asked for nor kept", func(t *testing.T) {
		if got := archivedRetention(t, filepath.Join(w.data, "raw/youtube/2026-01-13/180000-list.json")); len(got) != 0 {
			t.Fatalf("asked for %v before their days arrived", got)
		}
	})

	w.pass(t, secondPass)
	t.Run("the 7d curve fills in once every day through the Check-in's day has arrived", func(t *testing.T) {
		got, tail := curveRows(t, w.db, ""), " 2026-01-13T08:00:00Z 2026-01-20T17:00:00Z raw/youtube/2026-01-20/090000-list.json"
		if len(got) != 10 || got[0] != "youtubeShrt0000001-youtube 7d 0.1 1.12 0.71"+tail || got[9] != "youtubeShrt0000001-youtube 7d 1 0.31 0.55"+tail {
			t.Fatalf("curve rows:\n%s\nwant the fixture's 10 points", strings.Join(got, "\n"))
		}
	})

	t.Run("asks one report per Post and arrived 7d Check-in", func(t *testing.T) {
		got := archivedRetention(t, filepath.Join(w.data, "raw/youtube/2026-01-20/090000-list.json"))
		want := []string{"Live0000003 7d", "Long0000002 7d", "Shrt0000001 7d"}
		if !slices.Equal(got, want) {
			t.Fatalf("retention reports %v, want %v (Shrt0000004's 7d day has not arrived)", got, want)
		}
	})

	w.pass(t, secondPass.Add(24*time.Hour))
	t.Run("a Post and Check-in that has a curve is not asked again", func(t *testing.T) {
		got := archivedRetention(t, filepath.Join(w.data, "raw/youtube/2026-01-21/090000-list.json"))
		if want := []string{"Live0000003 7d", "Long0000002 7d"}; !slices.Equal(got, want) {
			t.Fatalf("retention reports %v, want %v", got, want)
		}
		var n int
		if err := w.db.QueryRow(`SELECT count(*) FROM retention_reads`).Scan(&n); err != nil || n != 10 {
			t.Fatalf("%d retention reads (%v), want the one curve's 10 points", n, err)
		}
	})

	t.Run("rebuilding from the archive gives the same rows", func(t *testing.T) {
		got, want := curveRows(t, rebuiltFrom(t, filepath.Join(w.data, "raw")), ""), curveRows(t, w.db, "")
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("rebuilt:\n%s\nfrom the passes:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
}

func rebuiltFrom(t *testing.T, rawDir string) *sql.DB {
	t.Helper()
	data := t.TempDir()
	if err := os.CopyFS(filepath.Join(data, "raw"), os.DirFS(rawDir)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Rebuild(data); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestRetentionFromArchive(t *testing.T) {
	got := curveRows(t, rebuiltFrom(t, "../../testdata/youtube-retention/raw"), "")
	const post, d7, d28 = "youtubeVid00000001-youtube", " 2026-01-13T08:00:00Z 2026-01-22T17:00:00Z raw/youtube/2026-01-22/090000-list.json", " 2026-02-03T08:00:00Z 2026-02-10T17:00:00Z raw/youtube/2026-02-10/090000-list.json"
	for _, want := range []string{post + " 7d 0.1 1.06 0.63" + d7, post + " 7d 1 0.29 0.52" + d7, post + " 28d 0.1 1.08 0.64" + d28, post + " 28d 0.5 0.65 NULL" + d28, post + " 28d 1 0.3 0.52" + d28} {
		if !slices.Contains(got, want) {
			t.Errorf("no row %q", want)
		}
	}
	if len(got) != 20 {
		t.Errorf("%d curve rows, want Vid00000001's 7d curve from its newer read and its 28d curve, 10 points each; Vid00000002's 7d day is past the account report's last day", len(got))
	}
	if t.Failed() {
		t.Log(strings.Join(got, "\n"))
	}
}

func TestRetentionReportShape(t *testing.T) {
	both, noWatch := `{"name": "elapsedVideoTimeRatio"}, {"name": "audienceWatchRatio"}`, `{"name": "elapsedVideoTimeRatio"}, {"name": "relativeRetentionPerformance"}`
	for _, c := range []struct {
		checkIn, headers string
		ok               bool
	}{{"7d", both, true}, {"7d", noWatch, false}, {"24h", both, false}, {"3d", both, false}} {
		b := `{"at": "2026-01-20T09:00:00-08:00", "account": {"columnHeaders": [{"name": "day"}], "rows": [["2026-01-17"]]},
			"retention": [{"video": "Vid00000001", "check_in": "` + c.checkIn + `", "published_at": "2026-01-06T01:00:00Z", "report": {"columnHeaders": [` + c.headers + `], "rows": [[0.5, 0.5]]}}]}`
		got, err := raw.Parse(youtube.Source, []byte(b), "raw/youtube/2026-01-20/090000-list.json")
		if (err == nil) != c.ok || c.ok && (len(got.Curves) != 1 || got.Curves[0].Relative != nil) {
			t.Errorf("%s curve with columns %s: %+v (%v), want ok %v with no relative retention", c.checkIn, c.headers, got.Curves, err, c.ok)
		}
	}
}

const retentionFixtures = "../../testdata/pass/youtube-retention"

var retentionPass = time.Date(2026, 2, 6, 9, 0, 0, 0, content.Pacific)

func TestRetention28dAfter7d(t *testing.T) {
	w := newWorld(t, retentionFixtures)
	w.collector.Curved = youtube.CurvedIn(w.data)
	w.pass(t, time.Date(2026, 1, 16, 9, 0, 0, 0, content.Pacific))
	if got := curveRows(t, w.db, `WHERE check_in = '7d'`); len(got) != 2 {
		t.Fatalf("7d curve rows:\n%s\nwant Ret0000001's 2 points", strings.Join(got, "\n"))
	}
	w.pass(t, retentionPass)
	if got := curveRows(t, w.db, `WHERE post_id = 'youtubeRet0000001-youtube' AND check_in = '28d'`); len(got) != 10 {
		t.Fatalf("Ret0000001 has %d 28d points after its 7d curve, want 10", len(got))
	}
}

func TestRetentionCurveChecks(t *testing.T) {
	const ret2 = "retention-Ret0000002-2026-01-27-2026-02-03.json"
	report := func(rows string) string {
		return `{"columnHeaders": [{"name": "elapsedVideoTimeRatio"}, {"name": "audienceWatchRatio"}, {"name": "relativeRetentionPerformance"}], "rows": ` + rows + `}`
	}
	for _, c := range []struct {
		name, file, body, reason string
		stored                   int
	}{
		{"a null audienceWatchRatio", ret2, "", "audienceWatchRatio is null at elapsedVideoTimeRatio 0.6", 0},
		{"an elapsedVideoTimeRatio below 0", ret2, report(`[[-0.01, 0.4, 0.5]]`), "out of range", 0},
		{"an elapsedVideoTimeRatio of 0", ret2, report(`[[0, 0.4, 0.5]]`), "out of range", 0},
		{"an elapsedVideoTimeRatio above 1", ret2, report(`[[1.01, 0.4, 0.5]]`), "out of range", 0},
		{"an audienceWatchRatio below 0", ret2, report(`[[0.5, -0.01, 0.5]]`), "out of range", 0},
		{"a relativeRetentionPerformance below 0", ret2, report(`[[0.5, 0.4, -0.01]]`), "out of range", 0},
		{"a relativeRetentionPerformance above 1", ret2, report(`[[0.5, 0.8, 1.01]]`), "out of range", 0},
		{"the values at and just inside each edge are stored", ret2, report(`[[0.01, 0, 0], [0.5, 0.01, 0.01], [0.99, 0.3, 0.99], [1, 0.2, 1]]`), "", 4},
		{"a repeated point", ret2, report(`[[0.5, 0.8, 0.6], [0.5, 0.7, 0.6]]`), "has elapsed 0.5 twice", 0},
		{"an elapsedVideoTimeRatio that is not a number", ret2, report(`[[0.5, 0.8, 0.6], ["x", 0.4, 0.5]]`), "elapsedVideoTimeRatio is x, not a number", 0},
		{"an audienceWatchRatio that is not a number", ret2, report(`[[0.5, 0.8, 0.6], [1.0, "x", 0.5]]`), "audienceWatchRatio is x, not a number", 0},
		{"a relativeRetentionPerformance that is not a number", ret2, report(`[[0.5, 0.8, 0.6], [1.0, 0.4, "x"]]`), "relativeRetentionPerformance is x, not a number", 0},
		{"a video listed twice", "playlistItems.json", `{"items": [
			{"contentDetails": {"videoId": "Ret0000002", "videoPublishedAt": "2026-01-27T18:00:00Z"}, "status": {"privacyStatus": "public"}},
			{"contentDetails": {"videoId": "Ret0000001", "videoPublishedAt": "2026-01-06T01:00:00Z"}, "status": {"privacyStatus": "public"}},
			{"contentDetails": {"videoId": "Ret0000001", "videoPublishedAt": "2026-01-06T01:00:00Z"}, "status": {"privacyStatus": "public"}}]}`,
			"audienceWatchRatio is null at elapsedVideoTimeRatio 0.6", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.CopyFS(dir, os.DirFS(retentionFixtures)); err != nil {
				t.Fatal(err)
			}
			if c.body != "" {
				if err := os.WriteFile(filepath.Join(dir, c.file), []byte(c.body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			w := newWorld(t, dir)
			if s := w.pass(t, retentionPass); s.Status != runs.Read || s.Listed != 2 {
				t.Fatalf("one bad curve stopped YouTube: %+v", s)
			}
			if got := curveRows(t, w.db, `WHERE post_id = 'youtubeRet0000002-youtube'`); len(got) != c.stored {
				t.Fatalf("Ret0000002 curve rows:\n%s\nwant %d", strings.Join(got, "\n"), c.stored)
			}
			var points, totals int
			if err := w.db.QueryRow(`SELECT (SELECT count(*) FROM retention_curves WHERE post_id = 'youtubeRet0000001-youtube' AND check_in = '28d'),
				(SELECT count(*) FROM account_totals WHERE from_day = '2026-02-03')`).Scan(&points, &totals); err != nil || points != 10 || totals != 3 {
				t.Fatalf("Ret0000001 has %d 28d points and 2026-02-03 has %d account totals (%v), want 10 and 3", points, totals, err)
			}
			list := filepath.Join(w.data, "raw/youtube/2026-02-06/090000-list.json")
			want := []string{"Ret0000001 28d"}
			if c.stored > 0 {
				want = append(want, "Ret0000002 7d")
			}
			if got := archivedRetention(t, list); !slices.Equal(got, want) {
				t.Fatalf("archived retention %v, want %v: Ret0000001's 7d day, 2026-01-12, is more than two weeks back", got, want)
			}
			const prefix = "youtube: the Analytics report dimensions=elapsedVideoTimeRatio metrics=audienceWatchRatio,relativeRetentionPerformance failed, so its numbers are not read this pass: retention of Ret0000002 at 7d: "
			l := w.log.String()
			if c.reason == "" && l != "" || c.reason != "" && (!strings.HasPrefix(l, prefix) || !strings.Contains(l, c.reason) || strings.Count(l, "\n") != 1) {
				t.Fatalf("log:\n%s\nwant one line naming Ret0000002 and %q, or none", l, c.reason)
			}
			if b, err := os.ReadFile(list); err != nil || !bytes.Contains(b, []byte(c.reason)) {
				t.Fatalf("the archive should give the reason (%v):\n%s", err, b)
			}
		})
	}
}

func TestRetentionCurvesForTwoPostsAtOneCheckIn(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(retentionFixtures)); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"playlistItems.json": `{"items": [
			{"contentDetails": {"videoId": "Ret0000002", "videoPublishedAt": "2026-01-27T18:00:00Z"}, "status": {"privacyStatus": "public"}},
			{"contentDetails": {"videoId": "Ret0000001", "videoPublishedAt": "2026-01-06T01:00:00Z"}, "status": {"privacyStatus": "public"}},
			{"contentDetails": {"videoId": "Ret0000003", "videoPublishedAt": "2026-01-06T01:00:00Z"}, "status": {"privacyStatus": "public"}}]}`,
		"retention-Ret0000002-2026-01-27-2026-02-03.json": `{"columnHeaders": [{"name": "elapsedVideoTimeRatio"}, {"name": "audienceWatchRatio"}, {"name": "relativeRetentionPerformance"}], "rows": [[0.5, 0.8, 0.6], [1.0, 0.4, 0.5]]}`,
		"retention-Ret0000003-2026-01-05-2026-01-12.json": `{"columnHeaders": [{"name": "elapsedVideoTimeRatio"}, {"name": "audienceWatchRatio"}, {"name": "relativeRetentionPerformance"}], "rows": [[0.5, 0.71, 0.62], [1.0, 0.3, 0.54]]}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	w := newWorld(t, dir)
	w.collector.Curved = youtube.CurvedIn(w.data)
	sevenDay := func() []string {
		var out []string
		for _, r := range curveRows(t, w.db, `WHERE check_in = '7d'`) {
			out = append(out, strings.Join(strings.Fields(r)[:4], " "))
		}
		return out
	}

	if s := w.pass(t, time.Date(2026, 1, 16, 9, 0, 0, 0, content.Pacific)); s.Status != runs.Read || s.Listed != 2 {
		t.Fatalf("two Posts reaching 7d in one pass stopped YouTube: %+v\n%s", s, w.log.String())
	}
	ret1, ret3 := []string{"youtubeRet0000001-youtube 7d 0.5 0.76", "youtubeRet0000001-youtube 7d 1 0.35"}, []string{"youtubeRet0000003-youtube 7d 0.5 0.71", "youtubeRet0000003-youtube 7d 1 0.3"}
	if got, want := sevenDay(), slices.Concat(ret1, ret3); !slices.Equal(got, want) {
		t.Fatalf("7d curves after one pass:\n%s\nwant Ret0000001's and Ret0000003's", strings.Join(got, "\n"))
	}

	w.pass(t, retentionPass)
	if got, want := sevenDay(), slices.Concat(ret1, []string{"youtubeRet0000002-youtube 7d 0.5 0.8", "youtubeRet0000002-youtube 7d 1 0.4"}, ret3); !slices.Equal(got, want) {
		t.Fatalf("7d curves after Ret0000002's came in a later pass:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

type refuseCurves struct{ refused *int }

func (r refuseCurves) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.Query().Get("dimensions") != "elapsedVideoTimeRatio" {
		return http.DefaultTransport.RoundTrip(req)
	}
	*r.refused++
	return &http.Response{StatusCode: http.StatusUnauthorized, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`)), Request: req}, nil
}

func TestRetentionRefusedToken(t *testing.T) {
	w := newWorld(t, retentionFixtures)
	var refused int
	w.collector.HTTP = &http.Client{Transport: refuseCurves{&refused}}
	s := w.pass(t, retentionPass)
	if refused == 0 || s.Status != runs.Skipped || s.Reason != "log in to YouTube again" {
		t.Fatalf("Google refused the token on %d retention reports, and the pass gave %+v, want skipped with log in to YouTube again", refused, s)
	}
	var n int
	if err := w.db.QueryRow(`SELECT count(*) FROM retention_reads`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d retention reads (%v), want none", n, err)
	}
}

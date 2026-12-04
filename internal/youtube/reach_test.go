package youtube_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/fakeyoutube"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
	"github.com/darrelldoesdevops/content-analytics/internal/youtube"
)

const (
	reachFixtures = "../../testdata/pass/youtube-reach"
	reachHeader   = "date,channel_id,video_id,traffic_source_type,traffic_source_detail,operating_system,device_type,video_thumbnail_impressions,video_thumbnail_impressions_ctr\n"
	reachLogLine  = "youtube: the Reporting API "
)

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
	if err := db.QueryRow(`SELECT group_concat(line, char(10)) FROM (SELECT r.report_id || ' ' || r.job_id || ' ' || r.start_time || ' ' || r.create_time || ' ' || r.raw_path || ' |' || COALESCE(' ' || w.day || ' ' || w.video_id || ' ' || w.traffic_source_type || ' ' || w.traffic_source_detail || ' ' || w.operating_system || ' ' || w.device_type || ' ' || quote(w.impressions) || ' ' || quote(w.ctr), '') AS line
		FROM youtube_reach_reports r LEFT JOIN youtube_reach_rows w USING (report_id) ORDER BY r.report_id, w.id)`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func reachKept(t *testing.T, db *sql.DB) []string {
	t.Helper()
	kept, err := store.KeptReach(db)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for id := range kept {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

func archivedLists(t *testing.T, data string) []map[string]json.RawMessage {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(data, "raw", "youtube", "*", "*-list.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no archived list.json (%v)", err)
	}
	var out []map[string]json.RawMessage
	for _, path := range files {
		b, err := os.ReadFile(path)
		var m map[string]json.RawMessage
		if err == nil {
			err = json.Unmarshal(b, &m)
		}
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, m)
	}
	return out
}

func number(v *float64) string {
	if v == nil {
		return "missing"
	}
	return fmt.Sprint(*v)
}

func editedReach(t *testing.T, edit func(dir string) error) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(reachFixtures)); err != nil {
		t.Fatal(err)
	}
	if err := edit(dir); err != nil {
		t.Fatal(err)
	}
	return dir
}

func replaceIn(name, from, to string) func(dir string) error {
	return func(dir string) error {
		path := filepath.Join(dir, name)
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Contains(b, []byte(from)) {
			return fmt.Errorf("%s has no %q", name, from)
		}
		return os.WriteFile(path, bytes.Replace(b, []byte(from), []byte(to), 1), 0o600)
	}
}

func reachFile(id, body string) func(dir string) error {
	return func(dir string) error {
		return os.WriteFile(filepath.Join(dir, "reach-"+id+".csv"), []byte(body), 0o600)
	}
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
	if s := w.pass(t, firstReach); s.Status != runs.Read || s.Listed != 2 || len(w.server.Downloads()) != 8 || w.log.Len() != 0 {
		t.Fatalf("first pass %+v downloaded %v, want the 8 reports created by then; log:\n%s", s, w.server.Downloads(), w.log.String())
	}

	t.Run("each kept file is a record row, an empty one too, read by its header in either date format", func(t *testing.T) {
		got := strings.Split(reachRecord(t, w.db), "\n")
		path := "raw/youtube/2026-01-14/090000-list.json"
		for _, want := range []string{
			"madeUpReach0105 madeUpReachJob 2026-01-05T08:00:00Z 2026-01-06T20:00:00Z " + path + " | 2026-01-05  3  21 2 50 0.04",
			"madeUpReach0107 madeUpReachJob 2026-01-07T08:00:00Z 2026-01-08T20:00:00Z " + path + " | 2026-01-07 Rch00000001 5 made up search 21 1 200 0.03",
			"madeUpReach0106 madeUpReachJob 2026-01-06T08:00:00Z 2026-01-07T20:00:00Z " + path + " |",
			"madeUpReach0109 madeUpReachJob 2026-01-09T08:00:00Z 2026-01-10T20:00:00Z " + path + " | 2026-01-09 Rch00000002 8  5 1 NULL 0",
			"madeUpReach0109 madeUpReachJob 2026-01-09T08:00:00Z 2026-01-10T20:00:00Z " + path + " | 2026-01-09 Rch00000002 9  5 1 0 NULL",
		} {
			if len(got) != 13 || !slices.Contains(got, want) {
				t.Fatalf("record lacks %q or has not 8 rows and 5 empty files:\n%s", want, strings.Join(got, "\n"))
			}
		}
	})

	t.Run("the record loads an empty number as missing and a 0 as 0", func(t *testing.T) {
		p, err := store.LoadParts(w.db)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range p.Reach {
			for _, row := range r.Rows {
				if r.Report == "madeUpReach0109" {
					got = append(got, fmt.Sprintf("%s:%s,%s", row.TrafficSourceType, number(row.Impressions), number(row.CTR)))
				}
			}
		}
		if fmt.Sprint(got) != "[7:250,0.08 8:missing,0 9:0,missing]" {
			t.Fatalf("madeUpReach0109's rows load as %v", got)
		}
	})

	t.Run("the archive keeps every page Google gave", func(t *testing.T) {
		lists := archivedLists(t, w.data)
		var r struct{ Jobs, Reports, Files []json.RawMessage }
		if err := json.Unmarshal(lists[0]["reach"], &r); err != nil || len(r.Jobs) != 1 || len(r.Reports) != 4 || len(r.Files) != 8 {
			t.Fatalf("archived %d jobs pages, %d reports pages and %d files (%v), want 1, 4 and 8", len(r.Jobs), len(r.Reports), len(r.Files), err)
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

func TestReachKeepsAReportOnceWhenDownloadedAgain(t *testing.T) {
	kept, again := reachWorld(t, reachFixtures), reachWorld(t, reachFixtures)
	kept.pass(t, firstReach)
	kept.pass(t, secondReach)
	again.pass(t, firstReach)
	again.collector.KeptReach = func() (map[string]bool, error) { return map[string]bool{}, nil }
	if s := again.pass(t, secondReach); s.Status != runs.Read || len(again.server.Downloads()) != 19 || again.log.Len() != 0 {
		t.Fatalf("a pass that downloads every report again: %+v, %d downloads; log:\n%s", s, len(again.server.Downloads()), again.log.String())
	}
	if got, want := reachRecord(t, again.db), reachRecord(t, kept.db); got != want {
		t.Fatalf("record:\n%s\nwant:\n%s", got, want)
	}
}

func TestReachFailureKeepsTheRest(t *testing.T) {
	w := reachWorld(t, reachFixtures)
	w.collector.ReportingURL = w.server.URL + "/nowhere"
	if s := w.pass(t, firstReach); s.Status != runs.Read || s.Listed != 2 {
		t.Fatalf("a failed reach report stopped the rest of YouTube: %+v", s)
	}
	if !strings.HasPrefix(w.log.String(), reachLogLine+"report channel_reach_combined_a1 failed, so its numbers are not read this pass: ") || strings.Count(w.log.String(), "\n") != 1 {
		t.Fatalf("log:\n%s", w.log.String())
	}
	var failures []struct{ Report string }
	if err := json.Unmarshal(archivedLists(t, w.data)[0]["failures"], &failures); err != nil || len(failures) != 1 || failures[0].Report != "report channel_reach_combined_a1" {
		t.Fatalf("archived failures %+v (%v)", failures, err)
	}
}

func TestReachBadFileSkipsOnlyThatFile(t *testing.T) {
	row := "20260106,UCmadeUpChannel00000001,Rch00000001,3,,21,2,"
	for _, c := range []struct {
		name string
		edit func(dir string) error
		says string
	}{
		{"a percent click-through", reachFile("madeUpReach0106", reachHeader+row+"50,4.0%\n"), `video_thumbnail_impressions_ctr "4.0%"`},
		{"a renamed click-through column", reachFile("madeUpReach0106", strings.Replace(reachHeader, "_ctr", "_rate", 1)+row+"50,0.04\n"), "no video_thumbnail_impressions_ctr column"},
		{"a slash date", reachFile("madeUpReach0106", reachHeader+strings.Replace(row, "20260106", "2026/01/06", 1)+"50,0.04\n"), `"2026/01/06"`},
		{"a negative count", reachFile("madeUpReach0106", reachHeader+row+"-5,0.04\n"), `video_thumbnail_impressions "-5"`},
		{"a NaN click-through", reachFile("madeUpReach0106", reachHeader+row+"50,NaN\n"), `video_thumbnail_impressions_ctr "NaN"`},
		{"an infinite click-through", reachFile("madeUpReach0106", reachHeader+row+"50,Infinity\n"), `video_thumbnail_impressions_ctr "Infinity"`},
		{"a row with too few fields", reachFile("madeUpReach0106", reachHeader+row+"50\n"), "wrong number of fields"},
		{"an empty file", reachFile("madeUpReach0106", ""), "no header row"},
		{"an empty endTime", replaceIn("reach-reports.json", `"endTime": "2026-01-07T08:00:00Z"`, `"endTime": ""`), "endTime"},
		{"an end before its start", replaceIn("reach-reports.json", `"endTime": "2026-01-07T08:00:00Z"`, `"endTime": "2026-01-06T07:00:00Z"`), "an end after its start"},
		{"a date for startTime", replaceIn("reach-reports.json", `"startTime": "2026-01-06T08:00:00Z"`, `"startTime": "2026-01-06"`), "startTime"},
		{"no createTime", replaceIn("reach-reports.json", `"createTime": "2026-01-07T20:00:00Z"`, `"createTime": ""`), "createTime"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := reachWorld(t, editedReach(t, c.edit))
			for i, at := range []time.Time{firstReach, secondReach} {
				s := w.pass(t, at)
				lines := strings.Split(strings.TrimSuffix(w.log.String(), "\n"), "\n")
				if s.Status != runs.Read || s.Listed != 2 || len(lines) != i+1 {
					t.Fatalf("pass %d: %+v; log:\n%s", i+1, s, w.log.String())
				}
				if l := lines[i]; !strings.HasPrefix(l, reachLogLine+"reach file madeUpReach0106 failed, so its numbers are not read this pass: ") || !strings.Contains(l, c.says) {
					t.Fatalf("pass %d logged %q, want madeUpReach0106 named and %q", i+1, l, c.says)
				}
			}
			if got := reachKept(t, w.db); len(got) != 10 || slices.Contains(got, "madeUpReach0106") {
				t.Fatalf("kept %v, want the 10 good reports", got)
			}
			if n := strings.Count(strings.Join(w.server.Downloads(), " "), "madeUpReach0106"); n != 2 {
				t.Fatalf("downloaded madeUpReach0106 %d times, want once a pass", n)
			}
			var failures []struct{ Report string }
			if err := json.Unmarshal(archivedLists(t, w.data)[0]["failures"], &failures); err != nil || len(failures) != 1 || failures[0].Report != "reach file madeUpReach0106" {
				t.Fatalf("archived failures %+v (%v)", failures, err)
			}
		})
	}

	t.Run("an end less than a second after its start", func(t *testing.T) {
		w := reachWorld(t, editedReach(t, replaceIn("reach-reports.json", `"startTime": "2026-01-06T08:00:00Z", "endTime": "2026-01-07T08:00:00Z"`, `"startTime": "2026-01-06T08:00:00Z", "endTime": "2026-01-06T08:00:00.5Z"`)))
		if s := w.pass(t, firstReach); s.Status != runs.Read || w.log.Len() != 0 || !slices.Contains(reachKept(t, w.db), "madeUpReach0106") {
			t.Fatalf("%+v; log:\n%s\nkept %v", s, w.log.String(), reachKept(t, w.db))
		}
		if _, err := w.db.Exec(`INSERT INTO youtube_reach_reports (report_id, job_id, start_time, end_time, create_time, read_at, raw_path, recorded_at) VALUES ('madeUpBackwards', 'j', '2026-01-06T08:00:00.5Z', '2026-01-06T08:00:00Z', '2026-01-07T20:00:00Z', '2026-01-14T17:00:00Z', 'sql', '2026-01-14T17:00:00Z')`); err == nil || !strings.Contains(err.Error(), "CHECK constraint failed") {
			t.Fatalf("the store took an end before its start: %v", err)
		}
	})

	t.Run("a byte order mark before the header", func(t *testing.T) {
		w := reachWorld(t, editedReach(t, reachFile("madeUpReach0106", "\ufeff"+reachHeader+row+"50,0.04\n")))
		if s := w.pass(t, firstReach); s.Status != runs.Read || w.log.Len() != 0 || !strings.Contains(reachRecord(t, w.db), "madeUpReach0106 madeUpReachJob 2026-01-06T08:00:00Z 2026-01-07T20:00:00Z raw/youtube/2026-01-14/090000-list.json | 2026-01-06 Rch00000001 3  21 2 50 0.04") {
			t.Fatalf("%+v; log:\n%s\nrecord:\n%s", s, w.log.String(), reachRecord(t, w.db))
		}
	})
}

func TestReachFileOverTheSizeLimitIsNotKept(t *testing.T) {
	line := "20260105,UCmadeUpChannel00000001,Rch00000001,3,,21,2,400,0.05\n"
	big := reachHeader + strings.Repeat(line, (64<<20)/len(line)+1)
	w := reachWorld(t, editedReach(t, reachFile("madeUpReach0105", big)))
	if s := w.pass(t, firstReach); s.Status != runs.Read || !strings.HasPrefix(w.log.String(), reachLogLine+"reach file madeUpReach0105 failed") || !strings.Contains(w.log.String(), "over 64 MiB") {
		t.Fatalf("%+v; log:\n%s", s, w.log.String())
	}
	if got := reachKept(t, w.db); len(got) != 7 || slices.Contains(got, "madeUpReach0105") {
		t.Fatalf("kept %v, want the 7 others", got)
	}
}

func TestReachParseSkipsABadFile(t *testing.T) {
	file := func(edit func(f map[string]any)) any {
		f := map[string]any{"csv": reachHeader, "report": map[string]string{"id": "madeUpBad", "jobId": "j", "startTime": "2026-01-05T08:00:00Z", "endTime": "2026-01-06T08:00:00Z", "createTime": "2026-01-06T20:00:00Z"}}
		edit(f)
		return f
	}
	meta := func(k, v string) func(f map[string]any) {
		return func(f map[string]any) { f["report"].(map[string]string)[k] = v }
	}
	for name, edit := range map[string]func(f map[string]any){
		"no id":               meta("id", ""),
		"no startTime":        meta("startTime", ""),
		"no endTime":          meta("endTime", ""),
		"no createTime":       meta("createTime", ""),
		"an end at its start": meta("endTime", "2026-01-05T08:00:00Z"),
		"a report as text":    func(f map[string]any) { f["report"] = "madeUpBad" },
		"a bad row":           func(f map[string]any) { f["csv"] = reachHeader + "20260105,c,v,3,,21,2,50,4.0%\n" },
	} {
		t.Run(name, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{"at": "2026-01-14T17:00:00Z", "reach": map[string]any{"files": []any{file(edit), file(meta("id", "madeUpGood"))}}})
			if err != nil {
				t.Fatal(err)
			}
			c, err := youtube.Parse(body, "raw/youtube/2026-01-14/090000-list.json")
			if err != nil || len(c.Reach) != 1 || c.Reach[0].Report != "madeUpGood" {
				t.Fatalf("Parse: %v, %+v; want only madeUpGood", err, c.Reach)
			}
		})
	}
}

type call struct {
	route string
	auth  bool
}

type reportingAPI struct {
	*httptest.Server
	mu    sync.Mutex
	calls []call
}

func (a *reportingAPI) seen() []call {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.calls)
}

type routes = map[string]func(a *reportingAPI, w http.ResponseWriter, r *http.Request)

func newReportingAPI(t *testing.T, routes routes) *reportingAPI {
	t.Helper()
	return startReportingAPI(t, routes, false)
}

func startReportingAPI(t *testing.T, routes routes, overTLS bool) *reportingAPI {
	t.Helper()
	a := &reportingAPI{}
	mux := http.NewServeMux()
	for pattern, h := range routes {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) { h(a, w, r) })
	}
	a.Server = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a.mu.Lock()
		a.calls = append(a.calls, call{r.Method + " " + r.URL.Path, r.Header.Get("Authorization") != ""})
		a.mu.Unlock()
		mux.ServeHTTP(w, r)
	}))
	if overTLS {
		a.StartTLS()
	} else {
		a.Start()
	}
	t.Cleanup(a.Close)
	return a
}

func reachJob(_ *reportingAPI, w http.ResponseWriter, _ *http.Request) {
	_, _ = io.WriteString(w, `{"jobs": [{"id": "madeUpJob", "reportTypeId": "channel_reach_combined_a1"}]}`)
}

func reachReports(links ...func(a *reportingAPI) string) func(a *reportingAPI, w http.ResponseWriter, r *http.Request) {
	return func(a *reportingAPI, w http.ResponseWriter, _ *http.Request) {
		var reports []map[string]string
		for i, link := range links {
			reports = append(reports, map[string]string{"id": fmt.Sprintf("madeUpR%d", i+1), "jobId": "madeUpJob", "startTime": "2026-01-05T08:00:00Z", "endTime": "2026-01-06T08:00:00Z", "createTime": "2026-01-06T20:00:00Z", "downloadUrl": link(a)})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"reports": reports})
	}
}

func headerOnly(_ *reportingAPI, w http.ResponseWriter, _ *http.Request) {
	_, _ = io.WriteString(w, reachHeader)
}

func TestReachFailedJobListNeverCreatesAJob(t *testing.T) {
	for _, c := range []struct {
		name string
		jobs func(a *reportingAPI, w http.ResponseWriter, r *http.Request)
		says string
	}{
		{"GET /jobs fails", func(_ *reportingAPI, w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"error": {"message": "made-up outage"}}`, http.StatusInternalServerError)
		}, "HTTP 500 made-up outage"},
		{"GET /jobs never ends", func(_ *reportingAPI, w http.ResponseWriter, r *http.Request) {
			_, _ = fmt.Fprintf(w, `{"jobs": [], "nextPageToken": "x%s"}`, r.URL.Query().Get("pageToken"))
		}, "more than 200 pages"},
		{"GET /jobs gives jobs that are not a list", func(_ *reportingAPI, w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"jobs": "madeUpJob"}`)
		}, "/jobs: json: cannot unmarshal"},
	} {
		t.Run(c.name, func(t *testing.T) {
			api := newReportingAPI(t, map[string]func(a *reportingAPI, w http.ResponseWriter, r *http.Request){"GET /v1/jobs": c.jobs})
			w := reachWorld(t, reachFixtures)
			w.collector.ReportingURL = api.URL + "/v1"
			if s := w.pass(t, firstReach); s.Status != runs.Read || !strings.HasPrefix(w.log.String(), reachLogLine+"report channel_reach_combined_a1 failed") || !strings.Contains(w.log.String(), c.says) {
				t.Fatalf("%+v; log:\n%s", s, w.log.String())
			}
			for _, got := range api.seen() {
				if got.route != "GET /v1/jobs" {
					t.Fatalf("after GET /jobs failed the collector sent %s", got.route)
				}
			}
		})
	}
}

func TestReachSignInStaysOnTheReportingAPI(t *testing.T) {
	other := newReportingAPI(t, map[string]func(a *reportingAPI, w http.ResponseWriter, r *http.Request){"GET /": headerOnly})
	for _, c := range []struct {
		name     string
		link     func(a *reportingAPI) string
		download func(a *reportingAPI, w http.ResponseWriter, r *http.Request)
		says     string
		tries    int
	}{
		{"a download URL on another host", func(*reportingAPI) string { return other.URL + "/v1/media/r" }, headerOnly, "is not on the Reporting API", 0},
		{"a download URL over another scheme", func(a *reportingAPI) string { return strings.Replace(a.URL, "http:", "https:", 1) + "/v1/media/r" }, headerOnly, "is not on the Reporting API", 0},
		{"a redirect to another port", func(a *reportingAPI) string { return a.URL + "/v1/media/r" }, func(_ *reportingAPI, w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, other.URL+"/elsewhere", http.StatusFound)
		}, "refused a redirect off 127.0.0.1", 0},
		{"a redirect loop on the Reporting API", func(a *reportingAPI) string { return a.URL + "/v1/media/r" }, func(_ *reportingAPI, w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, r.URL.String(), http.StatusFound)
		}, "stopped after 10 redirects", 10},
		{"a download URL that does not parse", func(a *reportingAPI) string { return a.URL + ":x/v1/media/r" }, headerOnly, "is not on the Reporting API", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			api := newReportingAPI(t, map[string]func(a *reportingAPI, w http.ResponseWriter, r *http.Request){
				"GET /v1/jobs":                   reachJob,
				"GET /v1/jobs/madeUpJob/reports": reachReports(c.link, func(a *reportingAPI) string { return a.URL + "/v1/media/ok" }),
				"GET /v1/media/r":                c.download,
				"GET /v1/media/ok":               headerOnly,
			})
			w := reachWorld(t, reachFixtures)
			w.collector.ReportingURL = api.URL + "/v1"
			s := w.pass(t, firstReach)
			if got := other.seen(); len(got) != 0 {
				t.Fatalf("another server got %+v", got)
			}
			if s.Status != runs.Read || !strings.HasPrefix(w.log.String(), reachLogLine+"reach file madeUpR1 failed") || !strings.Contains(w.log.String(), c.says) || strings.Count(w.log.String(), "\n") != 1 {
				t.Fatalf("%+v; log:\n%s", s, w.log.String())
			}
			if got := reachKept(t, w.db); !slices.Equal(got, []string{"madeUpR2"}) {
				t.Fatalf("kept %v, want only madeUpR2", got)
			}
			if got := strings.Count(fmt.Sprint(api.seen()), "/v1/media/r "); c.tries > 0 && got != c.tries {
				t.Fatalf("asked for the file %d times, want %d", got, c.tries)
			}
		})
	}
}

func TestReachRedirectNeverDropsToPlainHTTP(t *testing.T) {
	api := startReportingAPI(t, routes{
		"GET /v1/jobs":                   reachJob,
		"GET /v1/jobs/madeUpJob/reports": reachReports(func(a *reportingAPI) string { return a.URL + "/v1/media/r" }),
		"GET /v1/media/r": func(a *reportingAPI, w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, strings.Replace(a.URL, "https:", "http:", 1)+"/v1/media/plain", http.StatusFound)
		},
	}, true)
	w := reachWorld(t, reachFixtures)
	w.collector.ReportingURL = api.URL + "/v1"
	w.collector.HTTP.Transport = api.Client().Transport
	if s := w.pass(t, firstReach); s.Status != runs.Read || !strings.Contains(w.log.String(), "reach file madeUpR1 failed") || !strings.Contains(w.log.String(), "refused a redirect off 127.0.0.1") {
		t.Fatalf("%+v; log:\n%s", s, w.log.String())
	}
}

func TestReachKeepsTheFoundJobPastAnItemThatDoesNotDecode(t *testing.T) {
	api := newReportingAPI(t, routes{
		"GET /v1/jobs": func(_ *reportingAPI, w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"jobs": [{"id": "madeUpJob", "reportTypeId": "channel_reach_combined_a1"}, {"id": 7, "reportTypeId": "channel_reach_combined_a1"}]}`)
		},
		"GET /v1/jobs/madeUpJob/reports": reachReports(),
	})
	w := reachWorld(t, reachFixtures)
	w.collector.ReportingURL = api.URL + "/v1"
	if s := w.pass(t, firstReach); s.Status != runs.Read || w.log.Len() != 0 {
		t.Fatalf("%+v; log:\n%s", s, w.log.String())
	}
	if got := fmt.Sprint(api.seen()); got != "[{GET /v1/jobs true} {GET /v1/jobs/madeUpJob/reports true}]" {
		t.Fatalf("calls %s, want the found job's reports and no POST /jobs", got)
	}
}

func TestReachJobThatCannotBeCreated(t *testing.T) {
	for _, c := range []struct {
		name   string
		create func(a *reportingAPI, w http.ResponseWriter, r *http.Request)
		says   string
	}{
		{"POST /jobs fails", func(_ *reportingAPI, w http.ResponseWriter, _ *http.Request) {
			http.Error(w, `{"error": {"message": "made-up refusal"}}`, http.StatusForbidden)
		}, "/jobs: HTTP 403 made-up refusal"},
		{"POST /jobs gives no id", func(_ *reportingAPI, w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"reportTypeId": "channel_reach_combined_a1"}`)
		}, "the new reach job has no id"},
	} {
		t.Run(c.name, func(t *testing.T) {
			api := newReportingAPI(t, routes{
				"GET /v1/jobs":  func(_ *reportingAPI, w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{}`) },
				"POST /v1/jobs": c.create,
			})
			w := reachWorld(t, reachFixtures)
			w.collector.ReportingURL = api.URL + "/v1"
			if s := w.pass(t, firstReach); s.Status != runs.Read || !strings.HasPrefix(w.log.String(), reachLogLine+"report channel_reach_combined_a1 failed") || !strings.Contains(w.log.String(), c.says) {
				t.Fatalf("%+v; log:\n%s", s, w.log.String())
			}
			if got := api.seen(); len(got) != 2 {
				t.Fatalf("calls %+v, want only GET and POST /jobs", got)
			}
		})
	}
}

func TestReachFailedDownloadSkipsOnlyThatFile(t *testing.T) {
	var found atomic.Bool
	api := newReportingAPI(t, map[string]func(a *reportingAPI, w http.ResponseWriter, r *http.Request){
		"GET /v1/jobs": reachJob,
		"GET /v1/jobs/madeUpJob/reports": reachReports(func(a *reportingAPI) string { return a.URL + "/v1/media/r1" },
			func(a *reportingAPI) string { return a.URL + "/v1/media/r2" }),
		"GET /v1/media/r1": func(a *reportingAPI, w http.ResponseWriter, r *http.Request) {
			if !found.Load() {
				http.Error(w, `{"error": {"message": "made-up not found"}}`, http.StatusNotFound)
				return
			}
			headerOnly(a, w, r)
		},
		"GET /v1/media/r2": headerOnly,
	})
	w := reachWorld(t, reachFixtures)
	w.collector.ReportingURL = api.URL + "/v1"
	if s := w.pass(t, firstReach); s.Status != runs.Read || !strings.HasPrefix(w.log.String(), reachLogLine+"reach file madeUpR1 failed") || !strings.Contains(w.log.String(), "HTTP 404 made-up not found") {
		t.Fatalf("%+v; log:\n%s", s, w.log.String())
	}
	if got := reachKept(t, w.db); !slices.Equal(got, []string{"madeUpR2"}) {
		t.Fatalf("kept %v, want madeUpR2 after madeUpR1 failed", got)
	}
	found.Store(true)
	w.pass(t, secondReach)
	if got := reachKept(t, w.db); !slices.Equal(got, []string{"madeUpR1", "madeUpR2"}) {
		t.Fatalf("kept %v, want madeUpR1 on the next pass", got)
	}
}

func TestReachUnauthorizedSkipsTheList(t *testing.T) {
	deny := func(_ *reportingAPI, w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"error": {"code": 401, "status": "UNAUTHENTICATED"}}`, http.StatusUnauthorized)
	}
	for name, r := range map[string]routes{
		"on GET /jobs": {"GET /v1/jobs": deny},
		"on a download": {
			"GET /v1/jobs":                   reachJob,
			"GET /v1/jobs/madeUpJob/reports": reachReports(func(a *reportingAPI) string { return a.URL + "/v1/media/r" }),
			"GET /v1/media/r":                deny,
		},
	} {
		t.Run(name, func(t *testing.T) {
			api := newReportingAPI(t, r)
			w := reachWorld(t, reachFixtures)
			w.collector.ReportingURL = api.URL + "/v1"
			if s := w.pass(t, firstReach); s.Status != runs.Skipped || s.Reason != youtube.LogInAgain || w.log.Len() != 0 {
				t.Fatalf("a 401 from the Reporting API: %+v; log:\n%s", s, w.log.String())
			}
		})
	}
}

func TestNewReadsTheRealReportingAPI(t *testing.T) {
	root := t.TempDir()
	if err := fakeyoutube.WriteCredentials(root); err != nil {
		t.Fatal(err)
	}
	c, err := youtube.New(root)
	if err != nil || c == nil || c.ReportingURL != youtube.ReportingAPI || youtube.ReportingAPI != "https://youtubereporting.googleapis.com/v1" {
		t.Fatalf("New: %v %v", c, err)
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

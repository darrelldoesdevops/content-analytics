package youtube_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/runs"
)

func fixturesWith(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(fixtures)); err != nil {
		t.Fatal(err)
	}
	for name, body := range files {
		var err error
		if body == "" {
			err = os.Remove(filepath.Join(dir, name))
		} else {
			err = os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func (w *world) concurrentNumbers(t *testing.T) []string {
	t.Helper()
	rows, err := w.db.Query(`SELECT n.metric, n.value, r.as_of FROM raw_read_numbers n JOIN raw_reads r ON r.id = n.read_id WHERE n.metric LIKE '%concurrent%' ORDER BY 1, 3`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var metric, value, asOf string
		if err := rows.Scan(&metric, &value, &asOf); err != nil {
			t.Fatal(err)
		}
		out = append(out, metric+" "+value+" "+asOf)
	}
	return out
}

func TestNullConcurrentLeavesOnlyItselfMissing(t *testing.T) {
	w := newWorld(t, fixturesWith(t, map[string]string{"live-Live0000003.json": `{"kind":"youtubeAnalytics#resultTable","columnHeaders":[{"name":"livestreamPosition"},{"name":"averageConcurrentViewers"},{"name":"peakConcurrentViewers"}],"rows":[[0,3,5],[60,null,57]]}`}))
	w.pass(t, firstPass)
	if s := w.pass(t, secondPass); s.Status != runs.Read || s.Reads != 8 {
		t.Fatalf("second pass %+v, want YouTube read with its 8 Raw reads", s)
	}
	if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "peak_concurrent_viewers"); !o.is(57, "daily", "2026-01-15T08:00:00Z") {
		t.Fatalf("peak %+v", o)
	}
	if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "average_concurrent_viewers"); o.status != "not_yet_read" || o.value.Valid {
		t.Fatalf("a null average must stay missing, got %+v", o)
	}
	if o := w.observation(t, "youtubeShrt0000004-youtube", "24h", "views"); !o.is(2000, "daily", "") {
		t.Fatalf("another Post's views %+v", o)
	}
	if !strings.Contains(w.log.String(), "filters=video==Live0000003 failed, so its numbers are not read this pass: averageConcurrentViewers is not a number in every minute") {
		t.Fatalf("log %q does not say why the average is missing", w.log.String())
	}
}

func TestRefusedHistoryKeepsConcurrents(t *testing.T) {
	w := newWorld(t, fixturesWith(t, map[string]string{"fake.json": `{"fail": ["video-days-Live0000003.json"]}`}))
	w.pass(t, firstPass)
	w.pass(t, secondPass)
	if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "peak_concurrent_viewers"); !o.is(57, "daily", "2026-01-15T08:00:00Z") {
		t.Fatalf("the refused daily history report dropped the concurrents: %+v", o)
	}
	if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "engaged_views"); o.status != "not_yet_read" {
		t.Fatalf("engaged views came from a refused report: %+v", o)
	}
	var readAt, rawPath string
	if err := w.db.QueryRow(`SELECT r.read_at, r.raw_path FROM raw_reads r JOIN raw_read_numbers n ON n.read_id = r.id WHERE n.metric = 'peak_concurrent_viewers'`).Scan(&readAt, &rawPath); err != nil {
		t.Fatal(err)
	}
	if readAt != "2026-01-20T17:00:00Z" || rawPath != "raw/youtube/2026-01-20/090000-list.json" {
		t.Fatalf("the concurrents-only read has read_at %q and raw_path %q, want the pass's time and its archived file", readAt, rawPath)
	}
}

func TestRefusedConcurrentsNameTheVideo(t *testing.T) {
	w := newWorld(t, fixturesWith(t, map[string]string{"fake.json": `{"unsupported": ["livestreamPosition"]}`}))
	w.pass(t, firstPass)
	if s := w.pass(t, secondPass); s.Status != runs.Read || s.Reads != 8 {
		t.Fatalf("second pass %+v", s)
	}
	const want = "the Analytics report dimensions=livestreamPosition metrics=averageConcurrentViewers,peakConcurrentViewers filters=video==Live0000003 failed"
	if !strings.Contains(w.log.String(), want) {
		t.Fatalf("log %q does not name the video", w.log.String())
	}
	if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "views"); o.status != "read" {
		t.Fatalf("a refused concurrents report dropped the daily views: %+v", o)
	}
}

func TestNoConcurrentsReportStaysMissing(t *testing.T) {
	w := newWorld(t, fixturesWith(t, map[string]string{"live-Live0000003.json": ""}))
	w.pass(t, firstPass)
	w.pass(t, secondPass)
	if got := w.concurrentNumbers(t); len(got) != 0 {
		t.Fatalf("an empty report stored %v, want no number", got)
	}
	if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "peak_concurrent_viewers"); o.status != "not_yet_read" || o.value.Valid {
		t.Fatalf("peak %+v", o)
	}
	if !strings.Contains(w.log.String(), "filters=video==Live0000003 failed, so its numbers are not read this pass: Google sent no minutes") {
		t.Fatalf("log %q does not say why both numbers are missing", w.log.String())
	}
}

func TestConcurrentsOnlyAtFullCheckIns(t *testing.T) {
	w := newWorld(t, fixtures)
	w.pass(t, firstPass)
	w.pass(t, secondPass)
	want := "average_concurrent_viewers 31 2026-01-15T08:00:00Z|peak_concurrent_viewers 57 2026-01-15T08:00:00Z"
	if got := strings.Join(w.concurrentNumbers(t), "|"); got != want {
		t.Fatalf("concurrent numbers %s, want only the 7d Check-in's: %s", got, want)
	}
}

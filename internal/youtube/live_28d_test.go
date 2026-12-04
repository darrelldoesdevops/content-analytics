package youtube_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
	"github.com/darrelldoesdevops/content-analytics/internal/youtube"
)

func throughFebruary(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fixtures, "channel-days.json"))
	if err != nil {
		t.Fatal(err)
	}
	var report map[string]any
	if err := json.Unmarshal(b, &report); err != nil {
		t.Fatal(err)
	}
	rows, _ := report["rows"].([]any)
	for d := time.Date(2026, 1, 21, 0, 0, 0, 0, time.UTC); !d.After(time.Date(2026, 2, 20, 0, 0, 0, 0, time.UTC)); d = d.AddDate(0, 0, 1) {
		rows = append(rows, []any{d.Format(time.DateOnly), 100, 150, 2, 1})
	}
	report["rows"] = rows
	out, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}
	return fixturesWith(t, map[string]string{"channel-days.json": string(out)})
}

func pacific(month time.Month, day int) time.Time {
	return time.Date(2026, month, day, 9, 0, 0, 0, content.Pacific)
}

func TestConcurrentsNeverStandInForThePoll(t *testing.T) {
	dir := throughFebruary(t)
	w := newWorld(t, dir)
	for _, day := range []int{10, 15, 20} {
		w.pass(t, pacific(time.January, day))
	}
	if err := os.WriteFile(filepath.Join(dir, "fake.json"), []byte(`{"fail": ["video-days-Live0000003.json"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if s := w.pass(t, pacific(time.February, 8)); len(s.Due) != 1 {
		t.Fatalf("Feb 8 pass %+v: a read of concurrents alone stood in for the 28d poll", s)
	}
	if o := w.observation(t, "youtubeLive0000003-youtube", "28d", "likes"); !o.is(33, "poll", "") {
		t.Fatalf("28d likes %+v", o)
	}
	if o := w.observation(t, "youtubeLive0000003-youtube", "28d", "peak_concurrent_viewers"); !o.is(57, "daily", "2026-02-05T08:00:00Z") {
		t.Fatalf("28d peak %+v", o)
	}
}

func TestConcurrentsAt28d(t *testing.T) {
	w := newWorld(t, throughFebruary(t))
	w.pass(t, pacific(time.January, 10))
	w.pass(t, pacific(time.February, 8))
	want := "average_concurrent_viewers 31 2026-02-05T08:00:00Z|peak_concurrent_viewers 57 2026-02-05T08:00:00Z"
	if got := strings.Join(w.concurrentNumbers(t), "|"); got != want {
		t.Fatalf("concurrent numbers %s, want only the 28d Check-in's: %s", got, want)
	}
}

func TestConcurrentsWaitWhileNoDayHasArrived(t *testing.T) {
	w := newWorld(t, fixturesWith(t, map[string]string{"fake.json": `{"unsupported": ["day"]}`}))
	w.pass(t, firstPass)
	if s := w.pass(t, secondPass); s.Status != runs.Read {
		t.Fatalf("second pass %+v", s)
	}
	if got := w.concurrentNumbers(t); len(got) != 0 {
		t.Fatalf("stored %v though the account report, which says which days arrived, was refused", got)
	}
}

func TestNoMinutesAndNoHistoryKeepTheRest(t *testing.T) {
	w := newWorld(t, fixturesWith(t, map[string]string{
		"fake.json":             `{"fail": ["video-days-Live0000003.json"]}`,
		"live-Live0000003.json": `{"kind":"youtubeAnalytics#resultTable","columnHeaders":[{"name":"livestreamPosition"},{"name":"averageConcurrentViewers"},{"name":"peakConcurrentViewers"}],"rows":[]}`,
	}))
	w.pass(t, firstPass)
	if s := w.pass(t, secondPass); s.Status != runs.Read || s.Reads == 0 {
		t.Fatalf("second pass %+v: an empty concurrents report must not spoil the response", s)
	}
	if got := w.concurrentNumbers(t); len(got) != 0 {
		t.Fatalf("stored %v from a report with no minutes", got)
	}
}

func TestFirstPassReadsConcurrents(t *testing.T) {
	w := newWorld(t, fixtures)
	w.pass(t, secondPass)
	if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "peak_concurrent_viewers"); !o.is(57, "daily", "2026-01-15T08:00:00Z") {
		t.Fatalf("a Post typed live in this same pass got no concurrents: %+v", o)
	}
}

type unauthorizedConcurrents struct{ next http.RoundTripper }

func (u unauthorizedConcurrents) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.Contains(r.URL.RawQuery, "ConcurrentViewers") {
		return u.next.RoundTrip(r)
	}
	body := `{"error":{"code":401,"message":"Request had invalid authentication credentials."}}`
	return &http.Response{StatusCode: http.StatusUnauthorized, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewBufferString(body)), Request: r}, nil
}

func TestUnauthorizedConcurrentsSkipYouTube(t *testing.T) {
	w := newWorld(t, fixtures)
	w.collector.HTTP = &http.Client{Transport: unauthorizedConcurrents{http.DefaultTransport}}
	if s := w.pass(t, secondPass); s.Status != runs.Skipped || s.Reason != youtube.LogInAgain {
		t.Fatalf("pass %+v, want YouTube skipped with %q", s, youtube.LogInAgain)
	}
}

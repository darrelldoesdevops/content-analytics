package youtube_test

import (
	"bytes"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestConcurrentsDoNotStopThePoll(t *testing.T) {
	w := newWorld(t, fixtures)
	w.pass(t, firstPass)
	for day := 15; day <= 17; day++ {
		s := w.pass(t, time.Date(2026, 1, day, 9, 0, 0, 0, content.Pacific))
		if day == 15 && len(s.Due) != 1 {
			t.Fatalf("Jan 15 pass %+v, want Live0000003's 7d Check-in due for its poll", s)
		}
	}
	if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "likes"); !o.is(33, "poll", "") {
		t.Fatalf("Live0000003 7d likes %+v: the concurrents read stopped the poll", o)
	}
	if o := w.observation(t, "youtubeLive0000003-youtube", "7d", "peak_concurrent_viewers"); !o.is(57, "daily", "2026-01-15T08:00:00Z") {
		t.Fatalf("Live0000003 7d peak %+v", o)
	}
}

type brokenConcurrents struct {
	next  http.RoundTripper
	asked *[]string
}

func (b brokenConcurrents) RoundTrip(r *http.Request) (*http.Response, error) {
	if !strings.Contains(r.URL.RawQuery, "ConcurrentViewers") {
		return b.next.RoundTrip(r)
	}
	*b.asked = append(*b.asked, r.URL.Query().Get("startDate")+".."+r.URL.Query().Get("endDate"))
	body := `{"kind":"youtubeAnalytics#resultTable","columnHeaders":[{"name":"livestreamPosition"},{"name":"averageConcurrentViewers"},{"name":"peakConcurrentViewers"}],"rows":[[0,3]]}`
	return &http.Response{StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: io.NopCloser(bytes.NewBufferString(body)), Request: r}, nil
}

func TestBrokenConcurrentsReportKeepsTheRest(t *testing.T) {
	w := newWorld(t, fixtures)
	var asked []string
	w.collector.HTTP = &http.Client{Transport: brokenConcurrents{http.DefaultTransport, &asked}}
	w.pass(t, firstPass)
	if s := w.pass(t, secondPass); s.Reads != 8 {
		t.Fatalf("second pass %+v: a broken concurrents report must lose only its own numbers", s)
	}
	if strings.Join(asked, " ") != "2026-01-07..2026-01-14" {
		t.Fatalf("asked for %v, want the publish day through the 7d Check-in's day", asked)
	}
	if !strings.Contains(w.log.String(), "filters=video==Live0000003 failed") {
		t.Fatalf("log %q does not name the video", w.log.String())
	}
	if got := w.concurrentNumbers(t); len(got) != 0 {
		t.Fatalf("a broken report stored %v", got)
	}
}

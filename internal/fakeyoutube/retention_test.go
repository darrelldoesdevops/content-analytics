package fakeyoutube

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestRetentionReport(t *testing.T) {
	s := Start("../../testdata/pass/youtube", func() time.Time { return time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC) })
	defer s.Close()
	const access = "made-up-retention-test-access"
	s.issued = append(s.issued, access)
	documented := func() url.Values {
		return url.Values{"ids": {"channel==MINE"}, "startDate": {"2026-01-05"}, "endDate": {"2026-01-12"},
			"dimensions": {"elapsedVideoTimeRatio"}, "metrics": {"audienceWatchRatio,relativeRetentionPerformance"}, "filters": {"video==Shrt0000001"}}
	}
	ask := func(t *testing.T, q url.Values) (int, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, s.AnalyticsURL()+"/reports?"+q.Encode(), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+access)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		var body map[string]any
		if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, body
	}

	filters := func(f string) func(url.Values) { return func(q url.Values) { q.Set("filters", f) } }
	for _, c := range []struct {
		name   string
		edit   func(url.Values)
		status int
		rows   int
	}{
		{"the documented query gets the fixture's curve", func(url.Values) {}, http.StatusOK, 10},
		{"a video with no fixture gets no rows", filters("video==Long0000002"), http.StatusOK, 0},
		{"an end date with no fixture gets no rows", func(q url.Values) { q.Set("endDate", "2026-01-11") }, http.StatusOK, 0},
		{"refuses an end date before the start date", func(q url.Values) { q.Set("startDate", "2026-01-12"); q.Set("endDate", "2026-01-05") }, http.StatusBadRequest, 0},
		{"refuses a date that is not YYYY-MM-DD", func(q url.Values) { q.Set("startDate", "2026-1-5") }, http.StatusBadRequest, 0},
		{"the documented optional filters are accepted", filters("video==Shrt0000001;subscribedStatus==SUBSCRIBED;audienceType==ORGANIC;youtubeProduct==CORE"), http.StatusOK, 10},
		{"refuses creatorContentType as a second dimension", func(q url.Values) { q.Set("dimensions", "elapsedVideoTimeRatio,creatorContentType") }, http.StatusBadRequest, 0},
		{"refuses liveOrOnDemand as a second dimension", func(q url.Values) { q.Set("dimensions", "elapsedVideoTimeRatio,liveOrOnDemand") }, http.StatusBadRequest, 0},
		{"refuses day as a second dimension", func(q url.Values) { q.Set("dimensions", "day,elapsedVideoTimeRatio") }, http.StatusBadRequest, 0},
		{"refuses a comma list of videos", filters("video==Shrt0000001,Long0000002"), http.StatusBadRequest, 0},
		{"refuses no video filter", func(q url.Values) { q.Del("filters") }, http.StatusBadRequest, 0},
		{"refuses the filters key given twice", func(q url.Values) { q.Add("filters", "video==Long0000002") }, http.StatusBadRequest, 0},
		{"refuses the metrics key given twice", func(q url.Values) { q.Add("metrics", "audienceWatchRatio") }, http.StatusBadRequest, 0},
		{"refuses an empty video filter", filters("video=="), http.StatusBadRequest, 0},
		{"refuses an empty subscribedStatus filter", filters("video==Shrt0000001;subscribedStatus=="), http.StatusBadRequest, 0},
		{"refuses a country filter", filters("video==Shrt0000001;country==US"), http.StatusBadRequest, 0},
		{"refuses a sort", func(q url.Values) { q.Set("sort", "elapsedVideoTimeRatio") }, http.StatusBadRequest, 0},
		{"refuses maxResults", func(q url.Values) { q.Set("maxResults", "10") }, http.StatusBadRequest, 0},
		{"refuses a metric outside the five", func(q url.Values) {
			q.Set("metrics", "audienceWatchRatio,views")
			q.Set("filters", "video==Long0000002")
		}, http.StatusBadRequest, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			q := documented()
			c.edit(q)
			code, body := ask(t, q)
			rows, _ := body["rows"].([]any)
			headers, _ := body["columnHeaders"].([]any)
			if code != c.status || len(rows) != c.rows || (code == http.StatusOK && (rows == nil || len(headers) != 3)) {
				t.Fatalf("HTTP %d with %d rows, want HTTP %d with %d: %v", code, len(rows), c.status, c.rows, body)
			}
		})
	}
}

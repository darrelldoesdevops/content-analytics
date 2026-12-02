package fakeyoutube

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestConcurrentsFailWithoutPosition(t *testing.T) {
	s := Start("../../testdata/pass/youtube", func() time.Time { return time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC) })
	defer s.Close()
	res, err := http.PostForm(s.TokenURL(), url.Values{"client_id": {ClientID}, "client_secret": {ClientSecret}, "grant_type": {"refresh_token"}, "refresh_token": {RefreshToken}})
	if err != nil {
		t.Fatal(err)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	err = json.NewDecoder(res.Body).Decode(&tok)
	_ = res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		dims   string
		status int
		rows   int
	}{
		{"", http.StatusInternalServerError, 0},
		{"livestreamPosition", http.StatusOK, 10},
	} {
		q := url.Values{"ids": {"channel==MINE"}, "startDate": {"2026-01-07"}, "endDate": {"2026-01-14"},
			"metrics": {"averageConcurrentViewers,peakConcurrentViewers"}, "filters": {"video==Live0000003"}}
		if c.dims != "" {
			q.Set("dimensions", c.dims)
		}
		req, err := http.NewRequest(http.MethodGet, s.AnalyticsURL()+"/reports?"+q.Encode(), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		var report struct{ Rows [][]any }
		_ = json.NewDecoder(res.Body).Decode(&report)
		_ = res.Body.Close()
		if res.StatusCode != c.status || len(report.Rows) != c.rows {
			t.Errorf("dimensions %q: HTTP %d with %d rows, want %d with %d, as Google answered on a real run", c.dims, res.StatusCode, len(report.Rows), c.status, c.rows)
		}
	}
}

func TestDocumentedConcurrents(t *testing.T) {
	query := func(kv ...string) url.Values {
		q := url.Values{"ids": {"channel==MINE"}, "startDate": {"2026-01-07"}, "endDate": {"2026-01-14"}}
		for i := 0; i < len(kv); i += 2 {
			q.Set(kv[i], kv[i+1])
		}
		return q
	}
	both := "averageConcurrentViewers,peakConcurrentViewers"
	for _, c := range []struct {
		name string
		q    url.Values
		ok   bool
	}{
		{"one live video's concurrents", query("metrics", both, "filters", "video==abc"), true},
		{"by stream position", query("dimensions", "livestreamPosition", "metrics", "peakConcurrentViewers", "filters", "video==abc"), true},
		{"without a video", query("metrics", both), false},
		{"for two videos", query("metrics", both, "filters", "video==abc,def"), false},
		{"with views", query("metrics", "views,peakConcurrentViewers", "filters", "video==abc"), false},
		{"by day", query("dimensions", "day", "metrics", both, "filters", "video==abc"), false},
		{"by type", query("dimensions", "creatorContentType", "metrics", both, "filters", "video==abc"), false},
		{"live or on demand", query("metrics", both, "filters", "video==abc;liveOrOnDemand==LIVE"), false},
		{"sorted", query("metrics", both, "filters", "video==abc", "sort", "-peakConcurrentViewers"), false},
		{"with maxResults", query("metrics", both, "filters", "video==abc", "maxResults", "5"), false},
		{"by country instead of video", query("metrics", both, "filters", "country==US"), false},
		{"with no video id", query("metrics", both, "filters", "video=="), false},
		{"the same metric twice", query("metrics", "peakConcurrentViewers,peakConcurrentViewers", "filters", "video==abc"), false},
	} {
		if err := documented(c.q); (err == nil) != c.ok {
			t.Errorf("%s: documented says %v, want ok=%v", c.name, err, c.ok)
		}
	}
}

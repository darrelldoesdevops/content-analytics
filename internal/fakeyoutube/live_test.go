package fakeyoutube

import (
	"net/url"
	"testing"
)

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

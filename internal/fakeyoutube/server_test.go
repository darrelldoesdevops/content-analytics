package fakeyoutube

import (
	"net/url"
	"testing"
)

func TestDocumented(t *testing.T) {
	query := func(kv ...string) url.Values {
		q := url.Values{"ids": {"channel==MINE"}, "startDate": {"2026-01-01"}, "endDate": {"2026-01-13"}}
		for i := 0; i < len(kv); i += 2 {
			q.Set(kv[i], kv[i+1])
		}
		return q
	}
	for _, c := range []struct {
		name string
		q    url.Values
		ok   bool
	}{
		{"top videos with their type, which Google refuses", query("dimensions", "video,creatorContentType", "metrics", "views", "sort", "-views", "maxResults", "200"), false},
		{"top videos", query("dimensions", "video", "metrics", "views", "sort", "-views", "maxResults", "200"), true},
		{"one video's type", query("dimensions", "creatorContentType", "metrics", "views", "filters", "video==abc"), true},
		{"one video's type sorted", query("dimensions", "creatorContentType", "metrics", "views", "filters", "video==abc", "sort", "-views"), false},
		{"one video's type with likes", query("dimensions", "creatorContentType", "metrics", "likes", "filters", "video==abc"), false},
		{"top videos paged with startIndex", query("dimensions", "video,creatorContentType", "metrics", "views", "sort", "-views", "maxResults", "200", "startIndex", "201"), false},
		{"top videos without sort", query("dimensions", "video", "metrics", "views", "maxResults", "200"), false},
		{"top videos past 200", query("dimensions", "video", "metrics", "views", "sort", "-views", "maxResults", "250"), false},
		{"top videos filtered by video", query("dimensions", "video", "metrics", "views", "sort", "-views", "maxResults", "50", "filters", "video==a,b"), false},
		{"channel days", query("dimensions", "day", "metrics", "views,estimatedMinutesWatched,subscribersGained,subscribersLost", "sort", "day"), true},
		{"one video's days", query("dimensions", "day", "metrics", "views,engagedViews,shares,averageViewDuration,averageViewPercentage,subscribersGained", "filters", "video==abc", "sort", "day"), true},
		{"days by video", query("dimensions", "day,video", "metrics", "views"), false},
		{"days with maxResults", query("dimensions", "day", "metrics", "views", "maxResults", "10"), false},
		{"an undocumented metric", query("dimensions", "day", "metrics", "impressions"), false},
		{"no metrics", query("dimensions", "day"), false},
	} {
		if err := documented(c.q); (err == nil) != c.ok {
			t.Errorf("%s: documented says %v, want ok=%v", c.name, err, c.ok)
		}
	}
}

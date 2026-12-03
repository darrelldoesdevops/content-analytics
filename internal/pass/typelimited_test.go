package pass_test

import (
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func TestTypeLimitedNumbersDoNotServeACheckIn(t *testing.T) {
	published := time.Date(2026, 1, 5, 17, 0, 0, 0, content.Pacific)
	post := content.Post{ID: "yt-L1-youtube", Piece: "yt-L1", Platform: content.YouTube, Type: content.Live, URL: "https://www.youtube.com/watch?v=Live0000001", Published: &published}
	now := published.Add(8 * 24 * time.Hour)
	read := func(m content.Metric) raw.Read {
		var n content.Numbers
		n.Set(m, 40)
		return raw.Read{Post: post.ID, ReadAt: now, AsOf: now.Add(-time.Hour), Kind: content.Daily, Source: content.API, Numbers: n}
	}
	for _, c := range []struct {
		metric content.Metric
		want   string
	}{
		{"peak_concurrent_viewers", "yt-L1-youtube 7d"},
		{"views", ""},
	} {
		set := raw.Set{Posts: []content.Post{post}, Reads: []raw.Read{read(c.metric)}}
		if got := strings.Join(dueNames(pass.DueReads(set, content.Platforms, now)), ","); got != c.want {
			t.Errorf("after a read of %s alone, due %q, want %q", c.metric, got, c.want)
		}
	}
}

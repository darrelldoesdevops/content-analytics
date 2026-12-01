package youtube_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/youtube"
)

func listing(accountThrough string, videoDays ...string) []byte {
	var account []string
	for d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); d.Format(time.DateOnly) <= accountThrough; d = d.AddDate(0, 0, 1) {
		account = append(account, fmt.Sprintf(`["%s", 1000, 1500, 5, 1]`, d.Format(time.DateOnly)))
	}
	var rows []string
	for _, d := range videoDays {
		rows = append(rows, fmt.Sprintf(`["%s", 100, 80, 2, 20.0, 50.0, 1]`, d))
	}
	accountJSON := ""
	if accountThrough != "" {
		accountJSON = `"account": {"kind": "youtubeAnalytics#resultTable", "columnHeaders": [{"name": "day"}, {"name": "views"}, {"name": "estimatedMinutesWatched"}, {"name": "subscribersGained"}, {"name": "subscribersLost"}], "rows": [` + strings.Join(account, ",") + `]},`
	}
	return []byte(`{"at": "2026-01-20T09:00:00-08:00",
		"uploads": [{"items": [{"contentDetails": {"videoId": "Vid00000001", "videoPublishedAt": "2026-01-06T01:00:00Z"}, "status": {"privacyStatus": "public"}}]}],
		` + accountJSON + `
		"history": [{"video": "Vid00000001", "published_at": "2026-01-06T01:00:00Z", "report": {"kind": "youtubeAnalytics#resultTable",
			"columnHeaders": [{"name": "day"}, {"name": "views"}, {"name": "engagedViews"}, {"name": "shares"}, {"name": "averageViewDuration"}, {"name": "averageViewPercentage"}, {"name": "subscribersGained"}],
			"rows": [` + strings.Join(rows, ",") + `]}}]}`)
}

func sevenDay(t *testing.T, b []byte) (content.Numbers, bool) {
	t.Helper()
	c, err := youtube.Parse(b, "raw/youtube/2026-01-20/090000-list.json")
	if err != nil {
		t.Fatal(err)
	}
	asOf := time.Date(2026, 1, 13, 0, 0, 0, 0, content.Pacific)
	for _, r := range c.Reads {
		if r.Kind == content.Daily && r.AsOf.Equal(asOf) {
			return r.Numbers, true
		}
	}
	return content.Numbers{}, false
}

func TestPostTypeNames(t *testing.T) {
	for _, c := range []struct {
		rows string
		want content.PostType
	}{
		{`[["shorts", 14]]`, content.Short},
		{`[["SHORTS", 14]]`, content.Short},
		{`[["videoOnDemand", 14]]`, content.LongForm},
		{`[["VIDEO_ON_DEMAND", 14]]`, content.LongForm},
		{`[["liveStream", 14]]`, content.Live},
		{`[["LIVE_STREAM", 14]]`, content.Live},
		{`[["story", 14]]`, ""},
		{`[]`, ""},
		{`[["shorts", 2], ["videoOnDemand", 9]]`, content.LongForm},
	} {
		b := []byte(`{"at": "2026-01-20T09:00:00-08:00",
			"uploads": [{"items": [{"contentDetails": {"videoId": "Vid00000001", "videoPublishedAt": "2026-01-06T01:00:00Z"}, "status": {"privacyStatus": "public"}}]}],
			"types": [{"video": "Vid00000001", "report": {"kind": "youtubeAnalytics#resultTable",
				"columnHeaders": [{"name": "creatorContentType"}, {"name": "views"}], "rows": ` + c.rows + `}}]}`)
		got, err := youtube.Parse(b, "raw/youtube/2026-01-20/090000-list.json")
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Listed) != 1 || got.Listed[0].Type != c.want {
			t.Errorf("rows %s: listed %+v, want type %q", c.rows, got.Listed, c.want)
		}
	}
}

func TestDailyTotals(t *testing.T) {
	withoutJan7 := []string{"2026-01-05", "2026-01-06", "2026-01-08", "2026-01-09", "2026-01-10", "2026-01-11", "2026-01-12"}

	t.Run("a video's day with no row counts as 0 when the account report has that day", func(t *testing.T) {
		n, ok := sevenDay(t, listing("2026-01-17", withoutJan7...))
		if !ok {
			t.Fatal("no 7d daily total")
		}
		views, _ := n.Get("views")
		engaged, _ := n.Get("engaged_views")
		avg, _ := n.Get("average_watch_seconds")
		if views != 700 || engaged != 560 || avg != 20 {
			t.Fatalf("7d views %v, engaged %v, average %v; want 700, 560 and 20 with 2026-01-07 as 0", views, engaged, avg)
		}
	})

	t.Run("a day past the account report's last row stays missing", func(t *testing.T) {
		if n, ok := sevenDay(t, listing("2026-01-11", "2026-01-05", "2026-01-06", "2026-01-07", "2026-01-08", "2026-01-09", "2026-01-10", "2026-01-11")); ok {
			t.Fatalf("7d total %+v with no row for 2026-01-12", n)
		}
	})

	t.Run("with no account report every day needs its own row", func(t *testing.T) {
		if n, ok := sevenDay(t, listing("", withoutJan7...)); ok {
			t.Fatalf("7d total %+v with 2026-01-07 missing and no account report", n)
		}
	})
}

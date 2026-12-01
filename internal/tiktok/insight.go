package tiktok

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

type valueOf[T any] struct {
	Value *T `json:"value"`
}

type keyShare struct {
	Key   string `json:"key"`
	Value flex   `json:"value"`
}

type retained struct {
	Second flex `json:"second"`
	Rate   flex `json:"rate"`
}

type hourViews struct {
	Start flex `json:"start"`
	Views flex `json:"value"`
}

type insight struct {
	Status    *flex `json:"status_code"`
	VideoInfo *struct {
		ID         flexID `json:"aweme_id"`
		Statistics *struct {
			Plays    *flex `json:"play_count"`
			Diggs    *flex `json:"digg_count"`
			Comments *flex `json:"comment_count"`
			Shares   *flex `json:"share_count"`
			Collects *flex `json:"collect_count"`
		} `json:"statistics"`
	} `json:"video_info"`
	AverageWatch *valueOf[flex]        `json:"video_per_duration"`
	FinishRate   *valueOf[flex]        `json:"video_finish_rate"`
	NewFollowers *valueOf[flex]        `json:"video_new_followers"`
	Retention    *valueOf[[]retained]  `json:"video_retention"`
	TrafficShare *valueOf[[]keyShare]  `json:"video_page_percent"`
	HourlyViews  *valueOf[[]hourViews] `json:"video_vv_history_hourly"`
}

const (
	forYouKey = "For You"
	searchKey = "Search"
)

func scalar(v *valueOf[flex]) *flex {
	if v == nil {
		return nil
	}
	return v.Value
}

func parseInsight(b []byte, link string, published *time.Time, at time.Time, path string) ([]raw.Read, error) {
	var in insight
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err
	}
	if code, ok := in.Status.int64(); !ok || code != 0 {
		return nil, fmt.Errorf("the insight is not a successful response (status_code %s)", describe(in.Status))
	}
	if in.VideoInfo != nil && in.VideoInfo.ID != "" && string(in.VideoInfo.ID) != PostID(link) {
		return nil, fmt.Errorf("the insight is for video %s, not this Post", in.VideoInfo.ID)
	}
	var n content.Numbers
	var problems []string
	set := func(m content.Metric, f *flex, scale float64) {
		v := f.value()
		switch {
		case f != nil && f.bad != "":
			problems = append(problems, fmt.Sprintf("%s is %s, not a number", m, f.bad))
		case v == nil:
		case *v < 0 || (scale == 100 && *v > 1):
			problems = append(problems, fmt.Sprintf("%s %v is out of range", m, *v))
		default:
			n.Set(m, *v*scale)
		}
	}
	if in.VideoInfo != nil && in.VideoInfo.Statistics != nil {
		s := in.VideoInfo.Statistics
		set("views", s.Plays, 1)
		set("likes", s.Diggs, 1)
		set("comments", s.Comments, 1)
		set("shares", s.Shares, 1)
		set("saves", s.Collects, 1)
	}
	set("average_watch_seconds", scalar(in.AverageWatch), 1)
	set("completion_percent", scalar(in.FinishRate), 100)
	set("follows_attributed", scalar(in.NewFollowers), 1)
	if in.Retention != nil && in.Retention.Value != nil {
		set("three_second_hold_percent", threeSecondHold(*in.Retention.Value), 100)
	}
	if in.TrafficShare != nil && in.TrafficShare.Value != nil {
		set("for_you_percent", share(*in.TrafficShare.Value, forYouKey), 100)
		set("search_percent", share(*in.TrafficShare.Value, searchKey), 100)
	}

	var out []raw.Read
	if n.Len() > 0 {
		out = append(out, raw.Read{Path: path, URL: link, ReadAt: at, AsOf: at, Kind: content.Poll, Source: content.API, Numbers: n})
	}
	if published != nil && in.HourlyViews != nil && in.HourlyViews.Value != nil {
		if views, asOf, ok := viewsAt24h(*published, at, *in.HourlyViews.Value); ok {
			var day content.Numbers
			day.Set("views", views)
			out = append(out, raw.Read{Path: path, URL: link, ReadAt: at, AsOf: asOf, Kind: content.Daily, Source: content.API, Numbers: day})
		}
	}
	if len(out) == 0 && len(problems) > 0 {
		return nil, fmt.Errorf("no number could be read: %s", strings.Join(problems, "; "))
	}
	return out, nil
}

func describe(f *flex) string {
	switch {
	case f == nil:
		return "missing"
	case f.bad != "":
		return f.bad
	case f.v == nil:
		return "null"
	}
	return fmt.Sprint(*f.v)
}

func threeSecondHold(points []retained) *flex {
	for i, p := range points {
		if s := p.Second.value(); s != nil && *s == 3 {
			return &points[i].Rate
		}
	}
	return nil
}

func share(shares []keyShare, key string) *flex {
	for i, s := range shares {
		if s.Key == key {
			return &shares[i].Value
		}
	}
	return nil
}

func viewsAt24h(published, readAt time.Time, hours []hourViews) (float64, time.Time, bool) {
	byStart := map[int64][]*float64{}
	for _, h := range hours {
		start, ok := h.Start.int64()
		if ok && !time.Unix(start, 0).Add(time.Hour).After(readAt) {
			byStart[start] = append(byStart[start], h.Views.value())
		}
	}
	mark := published.Add(24 * time.Hour)
	var sum float64
	hour := published.Truncate(time.Hour)
	for ; hour.Before(mark); hour = hour.Add(time.Hour) {
		vs := byStart[hour.Unix()]
		if len(vs) != 1 || vs[0] == nil || *vs[0] < 0 {
			return 0, time.Time{}, false
		}
		sum += *vs[0]
	}
	return sum, hour, true
}

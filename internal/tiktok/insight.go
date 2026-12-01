package tiktok

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

type valueOf[T any] struct {
	Value *T `json:"value"`
}

type keyShare struct {
	Key   string   `json:"key"`
	Value *float64 `json:"value"`
}

type retained struct {
	Second *float64 `json:"second"`
	Rate   *float64 `json:"rate"`
}

type hourViews struct {
	Start *int64   `json:"start"`
	Views *float64 `json:"value"`
}

type insight struct {
	Status    *int `json:"status_code"`
	VideoInfo *struct {
		ID         string `json:"aweme_id"`
		Statistics *struct {
			Plays    *float64 `json:"play_count"`
			Diggs    *float64 `json:"digg_count"`
			Comments *float64 `json:"comment_count"`
			Shares   *float64 `json:"share_count"`
			Collects *float64 `json:"collect_count"`
		} `json:"statistics"`
	} `json:"video_info"`
	AverageWatch *valueOf[float64]     `json:"video_per_duration"`
	FinishRate   *valueOf[float64]     `json:"video_finish_rate"`
	NewFollowers *valueOf[float64]     `json:"video_new_followers"`
	Retention    *valueOf[[]retained]  `json:"video_retention"`
	TrafficShare *valueOf[[]keyShare]  `json:"video_page_percent"`
	HourlyViews  *valueOf[[]hourViews] `json:"video_vv_history_hourly"`
}

const (
	forYouKey = "For You"
	searchKey = "Search"
)

func parseInsight(b []byte, link string, published *time.Time, at time.Time, path string) ([]raw.Read, error) {
	var in insight
	if err := json.Unmarshal(b, &in); err != nil {
		return nil, err
	}
	if in.Status == nil || *in.Status != 0 {
		return nil, fmt.Errorf("the insight is not a successful response (status_code %v)", in.Status)
	}
	if in.VideoInfo != nil && in.VideoInfo.ID != "" && in.VideoInfo.ID != PostID(link) {
		return nil, fmt.Errorf("the insight is for video %s, not this Post", in.VideoInfo.ID)
	}
	var n content.Numbers
	set := func(m content.Metric, v *float64, scale float64) error {
		if v == nil {
			return nil
		}
		if *v < 0 || (scale == 100 && *v > 1) {
			return fmt.Errorf("%s: %v is out of range", m, *v)
		}
		n.Set(m, *v*scale)
		return nil
	}
	var errs []error
	if in.VideoInfo != nil && in.VideoInfo.Statistics != nil {
		s := in.VideoInfo.Statistics
		errs = append(errs, set("views", s.Plays, 1), set("likes", s.Diggs, 1), set("comments", s.Comments, 1), set("shares", s.Shares, 1), set("saves", s.Collects, 1))
	}
	if in.AverageWatch != nil {
		errs = append(errs, set("average_watch_seconds", in.AverageWatch.Value, 1))
	}
	if in.FinishRate != nil {
		errs = append(errs, set("completion_percent", in.FinishRate.Value, 100))
	}
	if in.NewFollowers != nil {
		errs = append(errs, set("follows_attributed", in.NewFollowers.Value, 1))
	}
	if in.Retention != nil && in.Retention.Value != nil {
		errs = append(errs, set("three_second_hold_percent", threeSecondHold(*in.Retention.Value), 100))
	}
	if in.TrafficShare != nil && in.TrafficShare.Value != nil {
		errs = append(errs, set("for_you_percent", share(*in.TrafficShare.Value, forYouKey), 100), set("search_percent", share(*in.TrafficShare.Value, searchKey), 100))
	}
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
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
	return out, nil
}

func threeSecondHold(points []retained) *float64 {
	for _, p := range points {
		if p.Second != nil && *p.Second == 3 {
			return p.Rate
		}
	}
	return nil
}

func share(shares []keyShare, key string) *float64 {
	for _, s := range shares {
		if s.Key == key {
			return s.Value
		}
	}
	return nil
}

func viewsAt24h(published, readAt time.Time, hours []hourViews) (float64, time.Time, bool) {
	byStart := map[int64][]*float64{}
	for _, h := range hours {
		if h.Start != nil && !time.Unix(*h.Start, 0).Add(time.Hour).After(readAt) {
			byStart[*h.Start] = append(byStart[*h.Start], h.Views)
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

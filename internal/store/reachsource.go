package store

import (
	"database/sql"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

const ctrPercent = 100

var reachDay = time.FixedZone("PST", -8*60*60)

var trafficSources = map[string]string{
	"0": "Direct or unknown", "1": "YouTube advertising", "3": "Browse features", "4": "YouTube channels",
	"5": "YouTube search", "7": "Suggested videos", "8": "Other YouTube features", "9": "External",
	"11": "Video cards and annotations", "14": "Playlists", "17": "Notifications", "18": "Playlist pages",
	"19": "Programming from claimed content", "20": "Interactive video endscreen", "23": "Stories", "24": "Shorts",
	"25": "Product Pages", "26": "Hashtag Pages", "27": "Sound Pages", "28": "Live redirect", "29": "Podcasts",
	"30": "Remixed video", "31": "Vertical live feed", "32": "Related video",
}

type reachSum struct{ impressions, rated, clicks float64 }

func (s *reachSum) add(row raw.ReachRow) {
	if row.Impressions == nil {
		return
	}
	s.impressions += *row.Impressions
	if row.CTR != nil {
		s.rated += *row.Impressions
		s.clicks += *row.Impressions * *row.CTR
	}
}

func (s reachSum) percent() (float64, bool) {
	if s.rated == 0 {
		return 0, false
	}
	return math.Round(s.clicks/s.rated*ctrPercent*100) / 100, true
}

func newestReach(reach []raw.Reach) map[string]*raw.Reach {
	won := map[string]*raw.Reach{}
	for i := range reach {
		r := &reach[i]
		for d := r.Start; d.Before(r.End); d = d.Add(24 * time.Hour) {
			k := d.In(reachDay).Format(time.DateOnly)
			if old := won[k]; old == nil || r.Created.After(old.Created) {
				won[k] = r
			}
		}
	}
	return won
}

func youtubeReach(tx *sql.Tx, set raw.Set) ([]content.Number, error) {
	won := newestReach(set.Reach)
	videos := map[string]content.Post{}
	for _, p := range set.Posts {
		if id, ok := strings.CutPrefix(raw.LinkKey(p.URL), "youtube.com/watch?v="); ok && p.Platform == content.YouTube && p.URL != "" {
			videos[id] = p
		}
	}
	days := make([]string, 0, len(won))
	for d := range won {
		days = append(days, d)
	}
	sort.Strings(days)
	type key struct{ post, source string }
	byDay := map[string]map[string]*reachSum{}
	for _, d := range days {
		r := won[d]
		sums := map[key]*reachSum{}
		var order []key
		byDay[d] = map[string]*reachSum{}
		for _, row := range r.Rows {
			p, ok := videos[row.Video]
			if row.Day != d || !ok {
				continue
			}
			k := key{string(p.ID), row.TrafficSourceType}
			if sums[k] == nil {
				sums[k] = &reachSum{}
				order = append(order, k)
			}
			sums[k].add(row)
			if byDay[d][row.Video] == nil {
				byDay[d][row.Video] = &reachSum{}
			}
			byDay[d][row.Video].add(row)
		}
		for _, k := range order {
			pct, ok := sums[k].percent()
			var ctr any
			if ok {
				ctr = pct
			}
			if _, err := tx.Exec(`INSERT INTO youtube_reach_by_source (post_id, day, traffic_source_type, traffic_source, impressions, click_through_percent, report_id, create_time, raw_path) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				k.post, d, k.source, nullable(trafficSources[k.source]), sums[k].impressions, ctr, r.Report, recTime(r.Created), r.Path); err != nil {
				return nil, fmt.Errorf("%s: %w", r.Path, err)
			}
		}
	}

	var out []content.Number
	for video, p := range videos {
		if p.Published == nil {
			continue
		}
		for _, c := range content.CheckIns {
			if c.ViewsOnly {
				continue
			}
			through := day(c.SpanFrom(*p.Published).Due.Add(-time.Nanosecond))
			var total reachSum
			var last *raw.Reach
			complete := true
			for d := day(*p.Published); d <= through; d = nextDay(d) {
				r, ok := won[d]
				if !ok {
					complete = false
					break
				}
				if s := byDay[d][video]; s != nil {
					total.impressions, total.rated, total.clicks = total.impressions+s.impressions, total.rated+s.rated, total.clicks+s.clicks
				}
				if last == nil || r.ReadAt.After(last.ReadAt) {
					last = r
				}
			}
			if !complete {
				continue
			}
			asOf := content.EndOfDay(mustDay(through))
			n := content.Number{Post: p.ID, Kind: content.Daily, Source: content.API, ReadAt: last.ReadAt, AsOf: asOf, RawPath: last.Path}
			n.Metric, n.Value = "thumbnail_impressions", total.impressions
			out = append(out, n)
			if pct, ok := total.percent(); ok {
				n.Metric, n.Value = "thumbnail_ctr_percent", pct
				out = append(out, n)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Post != b.Post || !a.AsOf.Equal(b.AsOf) {
			return a.Post < b.Post || (a.Post == b.Post && a.AsOf.Before(b.AsOf))
		}
		return a.Metric < b.Metric
	})
	return out, nil
}

func mustDay(d string) time.Time {
	t, _ := time.ParseInLocation(time.DateOnly, d, content.Pacific)
	return t
}

func nextDay(d string) string { return day(mustDay(d).AddDate(0, 0, 1)) }

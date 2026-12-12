package pass

import (
	"slices"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

// Wanted is a due Check-in that only a browser can read, with the numbers it
// still lacks. PastLimitHours is set when the Check-in's limit has passed and
// only a late read can still count.
type Wanted struct {
	Due
	Numbers        []content.Metric
	PastLimitHours *float64
}

// Span is the Check-in's Span for the Post.
func (w Wanted) Span() content.Span {
	origin, _ := w.Post.AgeOrigin()
	return w.CheckIn.SpanFrom(*origin)
}

// Limit is when the Check-in stops counting reads.
func (w Wanted) Limit() time.Time { return w.Span().Limit }

// Ends is when a read stops counting: the limit, or for a late read the end
// of the late window.
func (w Wanted) Ends() time.Time {
	if w.PastLimitHours != nil {
		return w.Span().LateUntil
	}
	return w.Limit()
}

// BrowserReads lists, most urgent first, the open Check-ins of linked Posts on
// the Platforms in collected that still lack a browser-only number, with only
// the ones still unread. A browser-only number is one the Check-in judges on
// the Platform that its collector does not read (collected) and that is not
// counted by hand. A Check-in past its limit stays open, marked late, until
// its late window ends, since a typed late read still counts.
func BrowserReads(set raw.Set, collected map[content.Platform][]content.Metric, now time.Time) []Wanted {
	numbers := numbersOf(set.Reads)
	var out []Wanted
	for _, p := range set.Posts {
		origin, _ := p.AgeOrigin()
		byAPI, ok := collected[p.Platform]
		if origin == nil || p.URL == "" || !ok {
			continue
		}
		obs := content.Observe(p, numbers)
		for _, c := range content.CheckIns {
			span := c.SpanFrom(*origin)
			late := span.HoursPastLimit(now)
			if !span.Counts(now) && late == nil {
				continue
			}
			var want []content.Metric
			for _, o := range obs {
				if o.CheckIn.Name == c.Name && o.Status == content.NotYetRead && !byHand[o.Metric] && !slices.Contains(byAPI, o.Metric) {
					want = append(want, o.Metric)
				}
			}
			if len(want) > 0 {
				out = append(out, Wanted{Due: Due{Post: p, CheckIn: c}, Numbers: want, PastLimitHours: late})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Wanted) int { return a.Ends().Compare(b.Ends()) })
	return out
}

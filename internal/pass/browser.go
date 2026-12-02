package pass

import (
	"slices"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

// Wanted is a due Check-in that only a browser can read, with the numbers it
// still lacks.
type Wanted struct {
	Due
	Numbers []content.Metric
}

// Limit is when the Check-in stops counting reads.
func (w Wanted) Limit() time.Time {
	origin, _ := w.Post.AgeOrigin()
	return origin.Add(w.CheckIn.Limit)
}

// BrowserReads lists, most urgent first, the open Check-ins of linked Posts on
// the Platforms in collected for which no browser-only number is read yet. A
// browser-only number is one the Check-in judges on the Platform that its
// collector does not read (collected) and that is not counted by hand.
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
			if !open(*origin, c, now) {
				continue
			}
			var want []content.Metric
			read := false
			for _, o := range obs {
				if o.CheckIn.Name != c.Name || byHand[o.Metric] || slices.Contains(byAPI, o.Metric) {
					continue
				}
				read = read || o.Status == content.Read
				if o.Status == content.NotYetRead {
					want = append(want, o.Metric)
				}
			}
			if !read && len(want) > 0 {
				out = append(out, Wanted{Due: Due{Post: p, CheckIn: c}, Numbers: want})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Wanted) int { return a.Limit().Compare(b.Limit()) })
	return out
}

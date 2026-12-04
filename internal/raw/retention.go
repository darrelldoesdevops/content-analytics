package raw

import (
	"fmt"
	"slices"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

// RetentionPoint is one point of a Post's audience retention curve at one
// Check-in: Elapsed, Watch and Relative are YouTube's elapsedVideoTimeRatio,
// audienceWatchRatio and relativeRetentionPerformance (nil when not
// returned). URL names the Post; Assemble sets Post from it.
type RetentionPoint struct {
	Post     content.PostID
	URL      string
	CheckIn  string
	Elapsed  float64
	Watch    float64
	Relative *float64
	AsOf     time.Time
	ReadAt   time.Time
	Path     string
}

// CheckRetention refuses a curve whose points are out of range or repeat a
// point.
func CheckRetention(points []RetentionPoint) error {
	seen := map[string]bool{}
	for _, r := range points {
		if r.URL == "" {
			return fmt.Errorf("a retention point with no link")
		}
		if !slices.ContainsFunc(content.CheckIns, func(c content.CheckIn) bool { return c.Name == r.CheckIn && !c.ViewsOnly }) {
			return fmt.Errorf("retention of %s at %q, not a Check-in judged on more than views", r.URL, r.CheckIn)
		}
		if r.Elapsed <= 0 || r.Elapsed > 1 || r.Watch < 0 || (r.Relative != nil && (*r.Relative < 0 || *r.Relative > 1)) {
			return fmt.Errorf("elapsedVideoTimeRatio %v, audienceWatchRatio %v or relativeRetentionPerformance is out of range", r.Elapsed, r.Watch)
		}
		k := fmt.Sprint(LinkKey(r.URL), r.CheckIn, r.ReadAt.UnixNano(), r.Elapsed)
		if seen[k] {
			return fmt.Errorf("retention of %s at %s has elapsed %v twice", r.URL, r.CheckIn, r.Elapsed)
		}
		seen[k] = true
	}
	return nil
}

func attachRetention(posts []content.Post, points []RetentionPoint) ([]RetentionPoint, error) {
	byLink := map[string]content.PostID{}
	for _, p := range posts {
		if p.URL != "" {
			byLink[LinkKey(p.URL)] = p.ID
		}
	}
	out := make([]RetentionPoint, 0, len(points))
	for _, r := range points {
		id, ok := byLink[LinkKey(r.URL)]
		if !ok {
			return nil, fmt.Errorf("%s: no Post has the link %s; a collector lists a Post before reading its retention", r.Path, r.URL)
		}
		r.Post = id
		out = append(out, r)
	}
	return out, nil
}

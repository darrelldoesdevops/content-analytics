package raw

import (
	"fmt"
	"net/url"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

// Listed is one Post a collector found on its Platform. Its link decides
// which Post it is: a known link is that Post, any other is a new Post that
// is the only Post of its own Piece outside any Batch, until it is linked.
// Type is empty when the Platform did not say; a Post keeps the latest one
// given.
type Listed struct {
	Platform    content.Platform
	Type        content.PostType
	Key         string
	URL         string
	PublishedAt *time.Time
	Path        string
}

// AccountTotal is one account-wide number for a Platform over whole Pacific
// days From through Through.
type AccountTotal struct {
	Platform content.Platform
	Metric   string
	Value    float64
	From     time.Time
	Through  time.Time
	ReadAt   time.Time
	Source   content.Source
	Path     string
}

// Span is the window a Visits read covers.
type Span string

const (
	DaySpan   Span = "day"
	SinceSpan Span = "since"
)

// The Vercel Web Analytics endpoints a Visits read comes from.
const (
	Aggregate = "aggregate"
	Count     = "count"
)

// Visits is one read of the checkout page's visitors and page views over
// Since through Until, both inclusive: one whole Pacific day, or the range
// from content.CheckoutFrom to the moment it was read. Endpoint is the Vercel
// endpoint asked, and VercelSince the start Vercel echoed back. A number not
// read is nil, never 0. A day Vercel refused has no numbers and a Reason.
type Visits struct {
	Span        Span
	Endpoint    string
	Since       time.Time
	Until       time.Time
	Visitors    *float64
	Pageviews   *float64
	VercelSince string
	Reason      string
	ReadAt      time.Time
	Path        string
}

// Day is the Pacific day a day read covers.
func (v Visits) Day() string { return v.Since.In(content.Pacific).Format(time.DateOnly) }

func (v Visits) check() error {
	switch v.Span {
	case DaySpan:
		y, m, d := v.Since.In(content.Pacific).Date()
		if !v.Since.Equal(time.Date(y, m, d, 0, 0, 0, 0, content.Pacific)) || !v.Until.Before(content.EndOfDay(v.Since.In(content.Pacific))) {
			return fmt.Errorf("visits for %s must cover one whole Pacific day", v.Day())
		}
	case SinceSpan:
		if !v.Since.Equal(content.CheckoutFrom) {
			return fmt.Errorf("visits since %s must start at %s", v.Since.Format(time.RFC3339), content.CheckoutFrom.Format(time.RFC3339))
		}
	default:
		return fmt.Errorf("visits span %q is not day or since", v.Span)
	}
	if !v.Until.After(v.Since) {
		return fmt.Errorf("visits for %s end before they start", v.Day())
	}
	if v.Endpoint != Aggregate && v.Endpoint != Count {
		return fmt.Errorf("visits for %s come from endpoint %q, not aggregate or count", v.Day(), v.Endpoint)
	}
	if (v.Reason == "") != (v.Visitors != nil || v.Pageviews != nil) {
		return fmt.Errorf("visits for %s need a number or the reason there is none, not both", v.Day())
	}
	for _, n := range []*float64{v.Visitors, v.Pageviews} {
		if n != nil && *n < 0 {
			return fmt.Errorf("visits for %s are negative", v.Day())
		}
	}
	return nil
}

// Collected is what a collector's archived response holds once parsed. Its Reads name
// their Post by URL; Load resolves them.
type Collected struct {
	Listed []Listed
	Reads  []Read
	Totals []AccountTotal
	Visits []Visits
	Reach  []Reach
	Curves []RetentionPoint
}

// Parser parses one response a collector archived under raw/<source>/.
type Parser func(b []byte, path string) (Collected, error)

var (
	parsersMu sync.RWMutex
	parsers   = map[string]Parser{}
)

func RegisterParser(source string, p Parser) {
	parsersMu.Lock()
	defer parsersMu.Unlock()
	parsers[source] = p
}

func Parse(source string, b []byte, path string) (Collected, error) {
	parsersMu.RLock()
	p, ok := parsers[source]
	parsersMu.RUnlock()
	if !ok {
		return Collected{}, fmt.Errorf("%s: no reader for source %q", path, source)
	}
	c, err := p(b, path)
	if err != nil {
		return Collected{}, fmt.Errorf("%s: %w", path, err)
	}
	for _, l := range c.Listed {
		if _, err := content.ParsePlatform(string(l.Platform)); err != nil {
			return Collected{}, fmt.Errorf("%s: %w", path, err)
		}
		if err := CheckURL(l.URL); err != nil {
			return Collected{}, fmt.Errorf("%s: listed Post: %w", path, err)
		}
		if alnum(l.Key) == "" {
			return Collected{}, fmt.Errorf("%s: listed Post %s has no key", path, l.URL)
		}
	}
	for _, r := range c.Reads {
		if r.URL == "" {
			return Collected{}, fmt.Errorf("%s: a read with no link", path)
		}
		if r.Numbers.Len() == 0 {
			return Collected{}, fmt.Errorf("%s: a read of %s with no numbers", path, r.URL)
		}
	}
	type totalKey struct {
		platform      content.Platform
		metric        string
		from, through string
	}
	seen := map[totalKey]bool{}
	for _, a := range c.Totals {
		if _, err := content.ParsePlatform(string(a.Platform)); err != nil {
			return Collected{}, fmt.Errorf("%s: account total: %w", path, err)
		}
		if _, err := content.ParseSource(string(a.Source)); err != nil {
			return Collected{}, fmt.Errorf("%s: account total: %w", path, err)
		}
		if a.Metric == "" || a.Through.Before(a.From) {
			return Collected{}, fmt.Errorf("%s: account total %q needs a metric and from no later than through", path, a.Metric)
		}
		k := totalKey{a.Platform, a.Metric, a.From.In(content.Pacific).Format(time.DateOnly), a.Through.In(content.Pacific).Format(time.DateOnly)}
		if seen[k] {
			return Collected{}, fmt.Errorf("%s: account total %s %s %s..%s appears twice", path, a.Platform, a.Metric, k.from, k.through)
		}
		seen[k] = true
	}
	for _, v := range c.Visits {
		if err := v.check(); err != nil {
			return Collected{}, fmt.Errorf("%s: %w", path, err)
		}
	}
	if err := CheckRetention(c.Curves); err != nil {
		return Collected{}, fmt.Errorf("%s: %w", path, err)
	}
	return c, nil
}

func WriteCollected(dataDir, source, name string, body []byte, at time.Time) (string, Collected, error) {
	if err := checkName("source", source); err != nil {
		return "", Collected{}, err
	}
	if name == "" || name != filepath.Base(name) || strings.HasPrefix(name, ".") {
		return "", Collected{}, fmt.Errorf("%s: response name %q is not a plain file name", source, name)
	}
	local := at.In(content.Pacific)
	var c Collected
	rel, err := writeUnique(dataDir, filepath.ToSlash(filepath.Join("raw", source, local.Format(time.DateOnly), local.Format("150405")+"-"+name)), body,
		func(rel string) error {
			var err error
			c, err = Parse(source, body, rel)
			return err
		})
	if err != nil {
		return "", Collected{}, err
	}
	return rel, c, nil
}

func LinkKey(s string) string {
	s = strings.TrimSpace(s)
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return strings.TrimRight(s, "/")
	}
	host := strings.TrimPrefix(strings.ToLower(u.Host), "www.")
	if id := youTubeVideo(host, u); id != "" {
		return "youtube.com/watch?v=" + id
	}
	key := host + strings.TrimRight(u.Path, "/")
	if v := u.Query().Get("v"); v != "" {
		key += "?v=" + v
	}
	return key
}

func youTubeVideo(host string, u *url.URL) string {
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	switch {
	case host == "youtu.be" && len(parts) == 1:
		return parts[0]
	case host != "youtube.com" && host != "m.youtube.com":
		return ""
	case len(parts) == 1 && parts[0] == "watch":
		return u.Query().Get("v")
	case len(parts) == 2 && (parts[0] == "shorts" || parts[0] == "live"):
		return parts[1]
	}
	return ""
}

func alnum(s string) string {
	return strings.Map(func(r rune) rune {
		if namePattern.MatchString(string(r)) {
			return r
		}
		return -1
	}, s)
}

func attach(posts []content.Post, c Collected) ([]content.Post, []Read, []Stray, error) {
	byLink := map[string]content.PostID{}
	onPlatform := map[string]content.PostID{}
	index := map[content.PostID]int{}
	for i, p := range posts {
		index[p.ID] = i
		if p.URL != "" {
			byLink[LinkKey(p.URL)] = p.ID
			onPlatform[string(p.Platform)+" "+LinkKey(p.URL)] = p.ID
		}
	}
	var strays []Stray
	for _, l := range c.Listed {
		key := LinkKey(l.URL)
		if id, ok := onPlatform[string(l.Platform)+" "+key]; ok {
			p := &posts[index[id]]
			if p.Published == nil && l.PublishedAt != nil {
				p.Published = l.PublishedAt
			}
			if l.Type != "" {
				p.Type = l.Type
			}
			continue
		}
		name := string(l.Platform) + alnum(l.Key)
		piece := content.NewPieceID("", name)
		p := content.Post{ID: piece.Post(l.Platform), Piece: piece, PieceName: name, Platform: l.Platform, Type: l.Type, URL: l.URL, Published: l.PublishedAt}
		if i, taken := index[p.ID]; taken {
			if old := posts[i]; old.Batch != "" || old.Platform != l.Platform {
				return nil, nil, nil, fmt.Errorf("listed Post %s would be %s, which is already a Post in Batch %s", l.URL, p.ID, old.Batch)
			}
			if l.Type != "" {
				posts[i].Type = l.Type
			}
			byLink[key], onPlatform[string(l.Platform)+" "+key] = p.ID, p.ID
			continue
		}
		strays = append(strays, Stray{Post: p.ID, Listed: l})
		index[p.ID] = len(posts)
		byLink[key], onPlatform[string(l.Platform)+" "+key] = p.ID, p.ID
		posts = append(posts, p)
	}
	sort.Slice(posts, func(i, j int) bool { return posts[i].ID < posts[j].ID })

	reads := make([]Read, 0, len(c.Reads))
	for _, r := range c.Reads {
		id, ok := byLink[LinkKey(r.URL)]
		if !ok {
			return nil, nil, nil, fmt.Errorf("%s: no Post has the link %s; a collector lists a Post before reading it", r.Path, r.URL)
		}
		r.Post = id
		reads = append(reads, r)
	}
	return posts, reads, strays, nil
}

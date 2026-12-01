// Package content holds the words of GLOSSARY.md as types: Platform, Piece,
// Post, Check-in and the metrics an Observation carries.
//
// A number that has not been read does not exist here. Numbers is the only
// collection of metric values, and its Get reports whether a value was read,
// so a missing number cannot be mistaken for zero.
package content

import (
	"fmt"
	"iter"
	"maps"
	"slices"
	"strings"
	"time"
	_ "time/tzdata"
)

var Pacific = mustLocation("America/Los_Angeles")

func mustLocation(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

type Platform string

const (
	YouTube   Platform = "youtube"
	TikTok    Platform = "tiktok"
	Instagram Platform = "instagram"
)

var Platforms = []Platform{YouTube, TikTok, Instagram}

func ParsePlatform(s string) (Platform, error) {
	p := Platform(strings.ToLower(strings.TrimSpace(s)))
	if slices.Contains(Platforms, p) {
		return p, nil
	}
	return "", fmt.Errorf("unknown platform %q (want youtube, tiktok or instagram)", s)
}

type PieceID string

func NewPieceID(batch, name string) PieceID {
	if batch == "" {
		return PieceID(name)
	}
	return PieceID(batch + "-" + name)
}

func (p PieceID) Post(pl Platform) PostID { return PostID(string(p) + "-" + string(pl)) }

type PostID string

type Post struct {
	ID        PostID
	Piece     PieceID
	Batch     string
	PieceName string
	Platform  Platform
	URL       string
	Planned   *time.Time
	Published *time.Time
}

type AgeBasis string

const (
	FromPublished AgeBasis = "published"
	FromPlanned   AgeBasis = "planned"
	FromUnknown   AgeBasis = "unknown"
)

// AgeOrigin is the moment a Post's ages are measured from: the actual publish
// time when known, otherwise the planned one.
func (p Post) AgeOrigin() (*time.Time, AgeBasis) {
	switch {
	case p.Published != nil:
		return p.Published, FromPublished
	case p.Planned != nil:
		return p.Planned, FromPlanned
	default:
		return nil, FromUnknown
	}
}

type Kind string

const (
	Poll  Kind = "poll"
	Daily Kind = "daily"
)

type Source string

const (
	API          Source = "api"
	StudioExport Source = "studio_export"
	Manual       Source = "manual"
)

var Sources = []Source{API, StudioExport, Manual}

func ParseSource(s string) (Source, error) {
	src := Source(strings.TrimSpace(s))
	if slices.Contains(Sources, src) {
		return src, nil
	}
	return "", fmt.Errorf("unknown source %q (want api, studio_export or manual)", s)
}

type Metric string

type MetricInfo struct {
	Name    Metric
	Unit    string
	Meaning string
	On      []Platform
}

var everywhere = Platforms

var metrics = []MetricInfo{
	{"views", "count", "Views as the platform counts them. YouTube counts every start or replay of a Short.", everywhere},
	{"engaged_views", "count", "YouTube engaged views: views by the older counting method, without replays.", []Platform{YouTube}},
	{"accounts_reached", "count", "Accounts the Post reached, as estimated by the platform.", []Platform{TikTok, Instagram}},
	{"likes", "count", "Likes.", everywhere},
	{"comments", "count", "Comments.", everywhere},
	{"shares", "count", "Shares. YouTube gives these only as daily totals.", everywhere},
	{"saves", "count", "Saves (TikTok favorites, Instagram saved).", []Platform{TikTok, Instagram}},
	{"profile_visits_attributed", "count", "Profile visits the platform credits to this Post. Instagram Reels have none.", []Platform{TikTok}},
	{"follows_attributed", "count", "Follows or subscribers the platform credits to this Post. Instagram shows it in the app only.", everywhere},
	{"average_watch_seconds", "seconds", "Average time watched per view.", everywhere},
	{"completion_percent", "percent", "Share of views watched to the end (TikTok: watched full video).", []Platform{TikTok}},
	{"explicit_project_question_authors", "count", "People who asked about the projects, counted by hand.", everywhere},
	{"thumbnail_impressions", "count", "YouTube registered thumbnail impressions.", []Platform{YouTube}},
	{"thumbnail_ctr_percent", "percent", "YouTube thumbnail click-through rate on registered impressions.", []Platform{YouTube}},
	{"watch_time_from_thumbnail_impressions_hours", "hours", "YouTube watch time from thumbnail impressions.", []Platform{YouTube}},
	{"shown_in_feed", "count", "Times YouTube showed the Short in the Shorts feed.", []Platform{YouTube}},
	{"stayed_to_watch_percent", "percent", "Share of feed showings that stayed to watch rather than swiping away (YouTube).", []Platform{YouTube}},
	{"average_percentage_viewed", "percent", "YouTube average percentage of the Short viewed.", []Platform{YouTube}},
}

func Metrics() []MetricInfo { return metrics }

func ParseMetric(s string) (Metric, error) {
	name := Metric(strings.ReplaceAll(strings.TrimSpace(s), "-", "_"))
	for _, m := range metrics {
		if m.Name == name {
			return name, nil
		}
	}
	return "", fmt.Errorf("unknown metric %q", s)
}

func (p Platform) Has(m Metric) bool {
	for _, info := range metrics {
		if info.Name == m {
			return slices.Contains(info.On, p)
		}
	}
	return false
}

// CheckIn is a point after a Post is published at which it is judged. Limit
// is the latest Post age at which a number still counts for it.
type CheckIn struct {
	Name      string
	Age       time.Duration
	Limit     time.Duration
	ViewsOnly bool
}

var CheckIns = []CheckIn{
	{Name: "24h", Age: 24 * time.Hour, Limit: 48 * time.Hour, ViewsOnly: true},
	{Name: "7d", Age: 7 * 24 * time.Hour, Limit: 9 * 24 * time.Hour},
	{Name: "28d", Age: 28 * 24 * time.Hour, Limit: 35 * 24 * time.Hour},
}

func (c CheckIn) Metrics() []Metric {
	if c.ViewsOnly {
		return []Metric{"views"}
	}
	out := make([]Metric, len(metrics))
	for i, m := range metrics {
		out[i] = m.Name
	}
	return out
}

// Numbers holds the values read in one Raw read. A metric that was not read
// is absent; Get says so instead of returning zero.
type Numbers struct {
	m map[Metric]float64
}

func (n *Numbers) Set(m Metric, v float64) {
	if n.m == nil {
		n.m = map[Metric]float64{}
	}
	n.m[m] = v
}

func (n Numbers) Get(m Metric) (float64, bool) {
	v, ok := n.m[m]
	return v, ok
}

func (n Numbers) Len() int { return len(n.m) }

func (n Numbers) All() iter.Seq2[Metric, float64] {
	return func(yield func(Metric, float64) bool) {
		for _, k := range slices.Sorted(maps.Keys(n.m)) {
			if !yield(k, n.m[k]) {
				return
			}
		}
	}
}

// Number is one value from one Raw read. ReadAt is when it was read; AsOf is
// the moment the running total stands at, which for a daily bucket is the end
// of its last Pacific day.
type Number struct {
	Post    PostID
	Metric  Metric
	Value   float64
	Kind    Kind
	Source  Source
	ReadAt  time.Time
	AsOf    time.Time
	RawPath string
}

type Status string

const (
	Read          Status = "read"
	NotYetRead    Status = "not_yet_read"
	NotOnPlatform Status = "not_on_platform"
)

type Observation struct {
	Post    PostID
	CheckIn CheckIn
	Metric  Metric
	Due     *time.Time
	Status  Status
	Number  *Number
}

var sourceRank = map[Source]int{API: 0, StudioExport: 1, Manual: 2}

// Observe gives every Check-in metric of a Post its Observation: the first
// number read at or after the Check-in's age and no later than its Limit,
// kept with the age at which it was actually read. Ages are taken at AsOf, so
// a daily bucket counts by the end of its last day, however late it was
// fetched. Each metric is chosen on its own, because a daily bucket can
// arrive days after the poll that gave the views.
func Observe(post Post, numbers []Number) []Observation {
	origin, _ := post.AgeOrigin()
	var out []Observation
	for _, c := range CheckIns {
		var due *time.Time
		if origin != nil {
			d := origin.Add(c.Age)
			due = &d
		}
		for _, m := range c.Metrics() {
			o := Observation{Post: post.ID, CheckIn: c, Metric: m, Due: due}
			if best := firstWithin(numbers, post.ID, m, origin, c); best != nil {
				o.Status, o.Number = Read, best
			} else if post.Platform.Has(m) {
				o.Status = NotYetRead
			} else {
				o.Status = NotOnPlatform
			}
			out = append(out, o)
		}
	}
	return out
}

func firstWithin(numbers []Number, post PostID, m Metric, origin *time.Time, c CheckIn) *Number {
	if origin == nil {
		return nil
	}
	due, last := origin.Add(c.Age), origin.Add(c.Limit)
	var best *Number
	for i := range numbers {
		n := &numbers[i]
		if n.Post != post || n.Metric != m || n.AsOf.Before(due) || n.AsOf.After(last) {
			continue
		}
		if best == nil || earlier(n, best) {
			best = n
		}
	}
	return best
}

func earlier(a, b *Number) bool {
	if !a.AsOf.Equal(b.AsOf) {
		return a.AsOf.Before(b.AsOf)
	}
	if sourceRank[a.Source] != sourceRank[b.Source] {
		return sourceRank[a.Source] < sourceRank[b.Source]
	}
	if a.Kind != b.Kind {
		return a.Kind == Poll
	}
	return a.ReadAt.Before(b.ReadAt)
}

// EndOfDay is the moment a daily bucket for the Pacific date day stands at:
// midnight Pacific at the start of the next day.
func EndOfDay(day time.Time) time.Time {
	y, m, d := day.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, Pacific)
}

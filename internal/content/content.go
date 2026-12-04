// Package content holds the words of GLOSSARY.md as types: Platform, Piece,
// Post, Check-in and the metrics an Observation carries.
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

// PostType is what the Platform says a Post is: a Short, a long-form video or
// a live stream. Empty when the Platform has not said.
type PostType string

const (
	Short    PostType = "short"
	LongForm PostType = "long_form"
	Live     PostType = "live"
)

type Post struct {
	ID        PostID
	Piece     PieceID
	Batch     string
	PieceName string
	Platform  Platform
	Type      PostType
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

// MetricInfo is one metric a Post can be read for. Types, when set, are the
// only Post types that have it; a Post of another type has it as
// NotOnPlatform.
type MetricInfo struct {
	Name    Metric
	Unit    Unit
	Meaning string
	On      []Platform
	Types   []PostType
}

var everywhere = Platforms

var metrics = []MetricInfo{
	{"views", UnitCount, "Views as the platform counts them. YouTube counts every start or replay of a Short.", everywhere, nil},
	{"engaged_views", UnitCount, "YouTube engaged views: views by the older counting method, without replays.", []Platform{YouTube}, nil},
	{"accounts_reached", UnitCount, "Accounts the Post reached, as estimated by the platform.", []Platform{TikTok, Instagram}, nil},
	{"likes", UnitCount, "Likes.", everywhere, nil},
	{"comments", UnitCount, "Comments.", everywhere, nil},
	{"shares", UnitCount, "Shares. YouTube gives these only as daily totals.", everywhere, nil},
	{"saves", UnitCount, "Saves (TikTok favorites, Instagram saved).", []Platform{TikTok, Instagram}, nil},
	{"profile_visits_attributed", UnitCount, "Profile visits the platform credits to this Post. Instagram: the Profile visits row under Profile activity in the Reel's web View insights, when shown; never the Profile activity total.", []Platform{TikTok, Instagram}, nil},
	{"follows_attributed", UnitCount, "Follows or subscribers the platform credits to this Post. Instagram shows it in the app only.", everywhere, nil},
	{"average_watch_seconds", UnitSeconds, "Average time watched per view.", everywhere, nil},
	{"reposts", UnitCount, "Reposts (Instagram).", []Platform{Instagram}, nil},
	{"completion_percent", UnitPercent, "Share of views watched to the end (TikTok: watched full video).", []Platform{TikTok}, nil},
	{"explicit_project_question_authors", UnitCount, "People who asked about the projects, counted by hand.", everywhere, nil},
	{"thumbnail_impressions", UnitCount, "YouTube registered thumbnail impressions.", []Platform{YouTube}, nil},
	{"thumbnail_ctr_percent", UnitPercent, "YouTube thumbnail click-through rate on registered impressions.", []Platform{YouTube}, nil},
	{"watch_time_from_thumbnail_impressions_hours", UnitHours, "YouTube watch time from thumbnail impressions.", []Platform{YouTube}, nil},
	{"shown_in_feed", UnitCount, "Times YouTube showed the Short in the Shorts feed.", []Platform{YouTube}, nil},
	{"stayed_to_watch_percent", UnitPercent, "Share of feed showings that stayed to watch rather than swiping away (YouTube).", []Platform{YouTube}, nil},
	{"average_percentage_viewed", UnitPercent, "YouTube average percentage of the Short viewed.", []Platform{YouTube}, nil},
	{"peak_concurrent_viewers", UnitCount, "YouTube peak concurrent viewers of a live stream: the highest of its per-minute peaks. Co-viewers included from 2026-11-16. Live Posts only.", []Platform{YouTube}, []PostType{Live}},
	{"average_concurrent_viewers", UnitCount, "Mean of YouTube's per-minute average concurrent viewers over a live stream, each minute weighted the same. Not YouTube's own whole-stream average, which the API does not return. Co-viewers included from 2026-11-16. Live Posts only.", []Platform{YouTube}, []PostType{Live}},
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

// Has reports whether the Post can have the metric: its Platform has it, and
// its type is one the metric is limited to, or not yet known.
func (p Post) Has(m Metric) bool {
	if !p.Platform.Has(m) {
		return false
	}
	types := typesOf(m)
	return len(types) == 0 || p.Type == "" || slices.Contains(types, p.Type)
}

// TypeLimited reports whether only some Post types have the metric, such as
// a live stream's concurrent viewers. Such a number never stands in for a
// Check-in's read.
func TypeLimited(m Metric) bool { return len(typesOf(m)) > 0 }

func typesOf(m Metric) []PostType {
	for _, info := range metrics {
		if info.Name == m {
			return info.Types
		}
	}
	return nil
}

func (p Platform) Has(m Metric) bool {
	for _, info := range metrics {
		if info.Name == m {
			return slices.Contains(info.On, p)
		}
	}
	return false
}

type CheckIn struct {
	Name      string
	age       time.Duration
	limit     time.Duration
	ViewsOnly bool
}

var CheckIns = []CheckIn{
	{Name: "24h", age: 24 * time.Hour, limit: 48 * time.Hour, ViewsOnly: true},
	{Name: "7d", age: 7 * 24 * time.Hour, limit: 9 * 24 * time.Hour},
	{Name: "28d", age: 28 * 24 * time.Hour, limit: 35 * 24 * time.Hour},
}

// LateAfter is the Post age past which a read still counts for the Check-in
// but is marked late: halfway from the Check-in's age to its limit.
func (c CheckIn) LateAfter() time.Duration { return c.age + (c.limit-c.age)/2 }

// Hours is the Check-in's age and limit in hours, for the store's check_ins
// table only.
func (c CheckIn) Hours() (age, limit float64) { return c.age.Hours(), c.limit.Hours() }

// CountedSince is the earliest publish time of a Post that still has a
// Check-in counting reads at now.
func CountedSince(now time.Time) time.Time { return now.Add(-CheckIns[len(CheckIns)-1].limit) }

// Span is when reads count for one Post at one Check-in: from Due, when the
// Post reaches the Check-in's age, to Limit, both included.
type Span struct {
	Due   time.Time
	Limit time.Time
}

// SpanFrom is the Check-in's Span for a Post whose age counts from origin.
func (c CheckIn) SpanFrom(origin time.Time) Span {
	return Span{Due: origin.Add(c.age), Limit: origin.Add(c.limit)}
}

// SpanDue is the Check-in's Span for a Post that reaches its age at due.
func (c CheckIn) SpanDue(due time.Time) Span {
	return Span{Due: due, Limit: due.Add(c.limit - c.age)}
}

// Counts reports whether a read as of t counts for the Check-in.
func (s Span) Counts(t time.Time) bool { return !t.Before(s.Due) && !t.After(s.Limit) }

// Timing is where a moment falls against a Span.
type Timing string

const (
	Upcoming  Timing = "upcoming"
	DueNow    Timing = "due"
	PastLimit Timing = "past limit"
)

// At is the Span's Timing at now.
func (s Span) At(now time.Time) Timing {
	switch {
	case now.After(s.Limit):
		return PastLimit
	case now.Before(s.Due):
		return Upcoming
	default:
		return DueNow
	}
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

func Observe(post Post, numbers []Number) []Observation {
	origin, _ := post.AgeOrigin()
	var out []Observation
	for _, c := range CheckIns {
		var due *time.Time
		if origin != nil {
			d := c.SpanFrom(*origin).Due
			due = &d
		}
		for _, m := range c.Metrics() {
			o := Observation{Post: post.ID, CheckIn: c, Metric: m, Due: due}
			if best := firstWithin(numbers, post.ID, m, origin, c); best != nil {
				o.Status, o.Number = Read, best
			} else if post.Has(m) {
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
	span := c.SpanFrom(*origin)
	var best *Number
	for i := range numbers {
		n := &numbers[i]
		if n.Post != post || n.Metric != m || !span.Counts(n.AsOf) {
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

func EndOfDay(day time.Time) time.Time {
	y, m, d := day.Date()
	return time.Date(y, m, d+1, 0, 0, 0, 0, Pacific)
}

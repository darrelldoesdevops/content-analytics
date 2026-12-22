package content

import (
	"math"
	"slices"
	"strings"
	"time"
)

// BaselineSize is how many other Posts a Baseline takes at most.
const BaselineSize = 30

// MinBaselinePosts is how many Posts a Baseline must rest on before a
// Multiple is given.
const MinBaselinePosts = 5

// BaselineOf names the Posts a Baseline takes: the Post's type, or
// MissingTypeUnknown, which takes every Post on the Platform.
func BaselineOf(t PostType) string {
	if t == "" {
		return MissingTypeUnknown.String()
	}
	return string(t)
}

// Typed reports whether the Platform says what type each Post is. Only
// YouTube does today.
func (p Platform) Typed() bool { return p == YouTube }

type PerView struct {
	Name    Metric
	Of      Metric
	Meaning string
}

var perViews = []PerView{
	{"follows_per_view", "follows_attributed", "Follows credited to the Post per 100 views."},
	{"comments_per_view", "comments", "Comments per 100 views."},
	{"likes_per_view", "likes", "Likes per 100 views."},
	{"saves_per_view", "saves", "Saves per 100 views."},
	{"shares_per_view", "shares", "Shares per 100 views."},
	{"profile_visits_per_view", "profile_visits_attributed", "Profile visits credited to the Post per 100 views."},
}

func PerViews() []PerView { return perViews }

// Judged is one known number of a Post at a Check-in, read or per view, with
// its Baseline and Multiple. Type is the Post's type, the only type its
// Baseline takes; empty when the type is unknown and the Baseline takes every
// type. Baseline is nil when no other Post has the number; Multiple is nil
// when there is no baseline yet. PastLimitHours is set when the number, or
// either part of a per-view rate, is a late read; such a number never enters
// another Post's Baseline.
type Judged struct {
	Post           PostID
	CheckIn        string
	Metric         Metric
	Value          float64
	Type           PostType
	Baseline       *float64
	BaselinePosts  int
	Multiple       *float64
	PastLimitHours *float64
}

type slot struct {
	post    PostID
	checkIn string
}

type group struct {
	platform Platform
	checkIn  string
	metric   Metric
}

type known struct {
	post      Post
	origin    time.Time
	value     float64
	pastLimit *float64
}

// LatestPastLimit is the most hours past the limit among the parts of a
// number, such as a per-view rate's two reads; nil when none is a late read.
func LatestPastLimit(hours ...*float64) *float64 {
	var out *float64
	for _, h := range hours {
		if h == nil {
			continue
		}
		v := *h
		if out != nil {
			v = math.Max(v, *out)
		}
		out = &v
	}
	return out
}

// Judge gives every read Observation, and every per-view number whose two
// parts are read, a Baseline from the same Platform's most recent Posts
// published before it at the same Check-in, leaving out the Post's own Batch.
// A Post with a type is compared only with Posts of that type; a Post with no
// type is compared with every Post on its Platform. A Post with only a
// planned date ranks by that date.
func Judge(posts []Post, obs []Observation) []Judged {
	byID := map[PostID]Post{}
	for _, p := range posts {
		byID[p.ID] = p
	}
	values := map[slot]*Numbers{}
	late := map[slot]map[Metric]*float64{}
	var slots []slot
	for _, o := range obs {
		if o.Status != Read || o.Number == nil {
			continue
		}
		s := slot{o.Post, o.CheckIn.Name}
		if values[s] == nil {
			values[s] = &Numbers{}
			late[s] = map[Metric]*float64{}
			slots = append(slots, s)
		}
		values[s].Set(o.Metric, o.Number.Value)
		late[s][o.Metric] = o.PastLimitHours
	}

	groups := map[group][]known{}
	for _, s := range slots {
		p, ok := byID[s.post]
		origin, _ := p.AgeOrigin()
		if !ok || origin == nil {
			continue
		}
		nums, pastLimit := values[s], late[s]
		if views, ok := nums.Get("views"); ok && views > 0 {
			for _, pv := range perViews {
				if v, ok := nums.Get(pv.Of); ok {
					nums.Set(pv.Name, v*100/views)
					pastLimit[pv.Name] = LatestPastLimit(pastLimit["views"], pastLimit[pv.Of])
				}
			}
		}
		for m, v := range nums.All() {
			g := group{p.Platform, s.checkIn, m}
			groups[g] = append(groups[g], known{p, *origin, v, pastLimit[m]})
		}
	}

	var out []Judged
	for g, entries := range groups {
		slices.SortFunc(entries, func(a, b known) int {
			if c := b.origin.Compare(a.origin); c != 0 {
				return c
			}
			return strings.Compare(string(a.post.ID), string(b.post.ID))
		})
		for _, e := range entries {
			out = append(out, judge(g, e, entries))
		}
	}
	slices.SortFunc(out, func(a, b Judged) int {
		if c := strings.Compare(string(a.Post), string(b.Post)); c != 0 {
			return c
		}
		if c := strings.Compare(a.CheckIn, b.CheckIn); c != 0 {
			return c
		}
		return strings.Compare(string(a.Metric), string(b.Metric))
	})
	return out
}

func judge(g group, e known, entries []known) Judged {
	j := Judged{Post: e.post.ID, CheckIn: g.checkIn, Metric: g.metric, Value: e.value, Type: e.post.Type, PastLimitHours: e.pastLimit}
	var others []float64
	for _, o := range entries {
		if len(others) == BaselineSize {
			break
		}
		if o.pastLimit != nil || !o.origin.Before(e.origin) || (e.post.Batch != "" && o.post.Batch == e.post.Batch) || (e.post.Type != "" && o.post.Type != e.post.Type) {
			continue
		}
		others = append(others, o.value)
	}
	j.BaselinePosts = len(others)
	if len(others) == 0 {
		return j
	}
	b := Median(others)
	j.Baseline = &b
	if b > 0 && len(others) >= MinBaselinePosts {
		m := e.value / b
		j.Multiple = &m
	}
	return j
}

// Median is the middle value of vs; with an even count, the mean of the two
// middle values.
func Median(vs []float64) float64 {
	s := slices.Clone(vs)
	slices.Sort(s)
	mid := len(s) / 2
	if len(s)%2 == 1 {
		return s[mid]
	}
	return (s[mid-1] + s[mid]) / 2
}

type Benchmark struct {
	Name      string
	Metric    Metric
	AppliesTo string
	Relation  string
	Low       float64
	High      *float64
	Unit      Unit
	AsWritten string
	Source    string
	Reference string
}

func upTo(v float64) *float64 { return &v }

const lc32 = "LC-32 TikTok Analytics, 00:19:33-00:20:26"

var benchmarks = []Benchmark{
	{Name: "comments per view", Metric: "comments_per_view", Relation: "about", Low: 1, Unit: UnitPercent, AsWritten: "~1%", Source: "Maria Wendt"},
	{Name: "follows per view", Metric: "follows_per_view", Relation: "about", Low: 2, Unit: UnitPercent, AsWritten: "~2%", Source: "Lana Kearney"},
	{Name: "completion", Metric: "completion_percent", AppliesTo: "videos 30 seconds or shorter", Relation: "between", Low: 40, High: upTo(50), Unit: UnitPercent, AsWritten: "40-50%", Source: "Lana Kearney", Reference: lc32},
	{Name: "completion", Metric: "completion_percent", AppliesTo: "videos around 1 minute", Relation: "between", Low: 20, High: upTo(30), Unit: UnitPercent, AsWritten: "about 20-30%", Source: "Lana Kearney", Reference: lc32},
	{Name: "completion", Metric: "completion_percent", AppliesTo: "videos over 90 seconds", Relation: "between", Low: 8, High: upTo(10), Unit: UnitPercent, AsWritten: "about 8-10%", Source: "Lana Kearney", Reference: lc32},
	{Name: "completion", Metric: "completion_percent", AppliesTo: "videos around 2 minutes", Relation: "about", Low: 5, Unit: UnitPercent, AsWritten: "about 5%", Source: "Lana Kearney", Reference: lc32},
	{Name: "3-second hold", Relation: "at_least", Low: 50, Unit: UnitPercent, AsWritten: ">=50%", Source: "Lana Kearney"},
	{Name: "For You share", Relation: "above", Low: 70, Unit: UnitPercent, AsWritten: ">70%", Source: "Lana Kearney"},
	{Name: "search share", Relation: "at_least", Low: 5, Unit: UnitPercent, AsWritten: ">=5%", Source: "Lana Kearney"},
	{Name: "checkout views", Relation: "between", Low: 50, High: upTo(100), Unit: UnitViewsPerDay, AsWritten: "50-100 a day", Source: "Maria Wendt"},
}

func Benchmarks() []Benchmark { return benchmarks }

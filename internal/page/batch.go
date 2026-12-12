package page

import (
	"database/sql"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

type batchScreen struct {
	AsOf            *string               `json:"as_of"`
	Batch           string                `json:"batch"`
	CheckIn         string                `json:"check_in"`
	DueAt           *string               `json:"due_at"`
	PreviousBatch   *string               `json:"previous_batch"`
	Medians         []batchMedian         `json:"medians"`
	CheckoutVisits  *checkoutSpan         `json:"checkout_visits"`
	CheckoutMissing content.MissingReason `json:"checkout_visits_missing,omitzero"`
	Posts           []batchPost           `json:"posts"`
	Next            string                `json:"next"`
	NumbersDigest   string                `json:"numbers_digest"`
	timing          string
	lateUntil       *string
}

type batchMedian struct {
	Platform        string                `json:"platform"`
	PostType        *string               `json:"post_type"`
	PostTypeMissing content.MissingReason `json:"post_type_missing,omitzero"`
	Metric          string                `json:"metric"`
	Unit            content.Unit          `json:"unit"`
	Median          float64               `json:"median"`
	Posts           int                   `json:"posts"`
	Previous        *float64              `json:"previous"`
	PreviousMissing reasonCounts          `json:"previous_missing,omitzero"`
	PreviousPosts   int                   `json:"previous_posts"`
}

type reasonCount struct {
	reason content.MissingReason
	posts  int
}

type reasonCounts []reasonCount

func (r reasonCounts) IsZero() bool { return len(r) == 0 }

func (r reasonCounts) String() string {
	b, _ := r.MarshalText()
	return string(b)
}

func (r reasonCounts) MarshalText() ([]byte, error) {
	var parts []string
	for _, c := range r {
		if c.posts == 0 {
			parts = append(parts, c.reason.String())
		} else {
			parts = append(parts, fmt.Sprintf("%s (%d)", c.reason, c.posts))
		}
	}
	return []byte(strings.Join(parts, ", ")), nil
}

type checkoutSpan struct {
	FromDay            string                `json:"from_day"`
	ThroughDay         string                `json:"through_day"`
	Visitors           *float64              `json:"visitors"`
	VisitorsMissing    content.MissingReason `json:"visitors_missing,omitzero"`
	DaysMissing        []string              `json:"days_missing"`
	IncludesOwnTraffic bool                  `json:"includes_own_traffic"`
}

type batchPost struct {
	Post       string                `json:"post"`
	Piece      string                `json:"piece"`
	Platform   string                `json:"platform"`
	Job        *string               `json:"job"`
	JobMissing content.MissingReason `json:"job_missing,omitzero"`
	Status     string                `json:"status"`
	Route      string                `json:"route"`
	Numbers    []shownNumber         `json:"numbers"`
}

type shownNumber struct {
	number
	Benchmarks []benchmark `json:"benchmarks,omitempty"`
}

type labelsScreen struct {
	AsOf              *string            `json:"as_of"`
	Batch             string             `json:"batch"`
	CheckIn           string             `json:"check_in"`
	MinPosts          int                `json:"min_posts"`
	Groups            []labelGroup       `json:"groups"`
	DimensionsSkipped []skippedDimension `json:"dimensions_skipped"`
	Calls             []callLine         `json:"calls"`
	CallRoute         string             `json:"call_route"`
	NumbersDigest     string             `json:"numbers_digest"`
}

type labelGroup struct {
	Dimension             string                `json:"dimension"`
	Value                 string                `json:"value"`
	Metric                string                `json:"metric"`
	Posts                 int                   `json:"posts"`
	Multiples             int                   `json:"multiples"`
	MedianMultiple        *float64              `json:"median_multiple"`
	MedianMultipleMissing content.MissingReason `json:"median_multiple_missing,omitzero"`
}

type skippedDimension struct {
	Dimension string `json:"dimension"`
	Value     string `json:"value"`
}

func batchRoute(batch, checkIn string) string {
	return "/api/batches/" + url.PathEscape(batch) + "/check-ins/" + checkIn
}

func readCheckIn(tx *sql.Tx, batch, checkIn string) (content.CheckIn, []store.PostRow, error) {
	var c content.CheckIn
	for _, x := range content.CheckIns {
		if x.Name == checkIn && !x.ViewsOnly {
			c = x
		}
	}
	if c.Name == "" {
		return c, nil, fmt.Errorf("no Batch read at %q; Batch reads are at 7d and 28d: %w", checkIn, errNotFound)
	}
	posts, err := store.Posts(tx, "")
	if err != nil {
		return c, nil, err
	}
	if !slices.ContainsFunc(posts, func(p store.PostRow) bool { return p.Batch == batch }) {
		return c, nil, fmt.Errorf("no Batch %q: %w", batch, errNotFound)
	}
	return c, posts, nil
}

func batchRead(tx *sql.Tx, batch, checkIn string, now time.Time) (batchScreen, error) {
	c, posts, err := readCheckIn(tx, batch, checkIn)
	if err != nil {
		return batchScreen{}, err
	}
	due := lastDue(posts, batch, c)
	out := batchScreen{AsOf: when(&now), Batch: batch, CheckIn: c.Name, DueAt: when(due), Posts: []batchPost{}, Next: batchRoute(batch, c.Name) + "/labels"}
	out.PreviousBatch = previousBatch(posts, batch)
	if out.Medians, err = medians(tx, posts, batch, out.PreviousBatch, c, now); err != nil {
		return out, err
	}
	var mine []store.PostRow
	for _, p := range posts {
		if p.Batch == batch {
			mine = append(mine, p)
		}
	}
	if out.CheckoutVisits, err = checkoutDuring(tx, mine); err != nil {
		return out, err
	}
	if out.CheckoutVisits == nil {
		out.CheckoutMissing = content.MissingNoPublishTime
	}
	var statuses []string
	for _, p := range mine {
		bp, err := postRead(tx, p, c, now)
		if err != nil {
			return out, err
		}
		out.Posts = append(out.Posts, bp)
		statuses = append(statuses, bp.Status)
	}
	out.timing = checkInTiming(due, statuses, now)
	if due != nil {
		if s := c.SpanDue(*due); s.CountsLate(now) {
			out.lateUntil = when(&s.LateUntil)
		}
	}
	return out, nil
}

func postRead(tx *sql.Tx, p store.PostRow, c content.CheckIn, now time.Time) (batchPost, error) {
	bp := batchPost{Post: p.ID, Piece: p.Piece, Platform: p.Platform, Route: "/api/pieces/" + url.PathEscape(p.Piece), Numbers: []shownNumber{}, JobMissing: content.MissingNotRegistered}
	labels, err := store.Labels(tx, p.Piece)
	if err != nil {
		return bp, err
	}
	for _, l := range labels {
		if job, ok := l.Labels[content.Job]; l.Piece == p.Piece && l.Registered && ok {
			bp.Job, bp.JobMissing = &job, content.MissingReason{}
		}
	}
	g, err := grid(tx, p, now)
	if err != nil {
		return bp, err
	}
	var lead []content.Metric
	if bp.Job != nil {
		lead = content.Leading(*bp.Job)
	}
	for _, cell := range g.CheckIns {
		if cell.CheckIn != c.Name {
			continue
		}
		bp.Status = cell.Status
		for _, m := range lead {
			for _, n := range cell.Numbers {
				if n.Metric == string(m) {
					bp.Numbers = append(bp.Numbers, shown(n))
				}
			}
		}
		for _, n := range cell.Numbers {
			if n.Value != nil && !slices.Contains(lead, content.Metric(n.Metric)) {
				bp.Numbers = append(bp.Numbers, shown(n))
			}
		}
	}
	return bp, nil
}

func shown(n number) shownNumber {
	s := shownNumber{number: n}
	for _, b := range content.Benchmarks() {
		if string(b.Metric) == n.Metric {
			s.Benchmarks = append(s.Benchmarks, benchmark{Name: b.Name, AppliesTo: b.AppliesTo, Low: b.Low, High: b.High, Unit: b.Unit, AsWritten: b.AsWritten, Source: b.Source})
		}
	}
	return s
}

func previousBatch(posts []store.PostRow, batch string) *string {
	first := map[string]time.Time{}
	for _, p := range posts {
		if p.Batch == "" || p.Origin == nil {
			continue
		}
		if t, ok := first[p.Batch]; !ok || p.Origin.Before(t) {
			first[p.Batch] = *p.Origin
		}
	}
	if _, ok := first[batch]; !ok {
		return nil
	}
	order := slices.SortedFunc(maps.Keys(first), func(a, b string) int {
		if c := first[a].Compare(first[b]); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})
	if i := slices.Index(order, batch); i > 0 {
		return &order[i-1]
	}
	return nil
}

func metricOrder() ([]string, map[string]content.Unit) {
	var names []string
	units := map[string]content.Unit{}
	for _, m := range content.Metrics() {
		names = append(names, string(m.Name))
		units[string(m.Name)] = m.Unit
	}
	for _, pv := range content.PerViews() {
		names = append(names, string(pv.Name))
		units[string(pv.Name)] = content.UnitPercent
	}
	return names, units
}

var postTypes = []content.PostType{content.Short, content.LongForm, content.Live, ""}

type medianKey struct {
	batch, platform string
	postType        content.PostType
	metric          string
}

func medians(tx *sql.Tx, posts []store.PostRow, batch string, prev *string, c content.CheckIn, now time.Time) ([]batchMedian, error) {
	previous := ""
	if prev != nil {
		previous = *prev
	}
	rows, err := tx.Query(`
		SELECT pc.batch, p.platform, COALESCE(p.post_type, ''), x.metric, x.value
		FROM multiples x JOIN posts p ON p.id = x.post_id JOIN pieces pc ON pc.id = p.piece_id
		WHERE x.check_in = ? AND pc.batch IN (?, ?)`, c.Name, batch, previous)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	values := map[medianKey][]float64{}
	for rows.Next() {
		var k medianKey
		var v float64
		if err := rows.Scan(&k.batch, &k.platform, &k.postType, &k.metric, &v); err != nil {
			return nil, err
		}
		values[k] = append(values[k], v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	types, err := store.PostTypes(tx)
	if err != nil {
		return nil, err
	}
	names, units := metricOrder()
	out := []batchMedian{}
	for _, pl := range content.Platforms {
		for _, t := range postTypes {
			for _, m := range names {
				these := values[medianKey{batch, string(pl), t, m}]
				if len(these) == 0 {
					continue
				}
				row := batchMedian{Platform: string(pl), Metric: m, Unit: units[m], Median: round(content.Median(these)), Posts: len(these)}
				if t == "" {
					row.PostTypeMissing = content.MissingTypeUnknown
				} else {
					row.PostType = (*string)(&t)
				}
				var before []float64
				for _, bt := range postTypes {
					if t == "" || bt == t {
						before = append(before, values[medianKey{previous, string(pl), bt, m}]...)
					}
				}
				if len(before) > 0 {
					v := round(content.Median(before))
					row.Previous, row.PreviousPosts = &v, len(before)
				} else {
					if row.PreviousMissing, err = previousMissing(tx, posts, types, previous, pl, t, m, c, now); err != nil {
						return nil, err
					}
				}
				out = append(out, row)
			}
		}
	}
	return out, nil
}

func previousMissing(tx *sql.Tx, posts []store.PostRow, types map[string]content.PostType, previous string, pl content.Platform, t content.PostType, metric string, c content.CheckIn, now time.Time) (reasonCounts, error) {
	counts := map[content.MissingReason]int{}
	for _, p := range posts {
		if previous == "" || p.Batch != previous || p.Platform != string(pl) || (t != "" && types[p.ID] != t) {
			continue
		}
		obs, err := store.Observations(tx, p.ID)
		if err != nil {
			return nil, err
		}
		_, _, _, due := store.CheckInStatus(c, obs, now)
		counts[whyMissing(c, metric, obs, due, now)]++
	}
	if len(counts) == 0 {
		return reasonCounts{{reason: content.MissingNoBaseline}}, nil
	}
	var out reasonCounts
	for r, n := range counts {
		out = append(out, reasonCount{r, n})
	}
	order := content.MissingReasons()
	slices.SortFunc(out, func(a, b reasonCount) int {
		if a.posts != b.posts {
			return b.posts - a.posts
		}
		return slices.Index(order, a.reason) - slices.Index(order, b.reason)
	})
	return out, nil
}

func checkoutDuring(tx *sql.Tx, posts []store.PostRow) (*checkoutSpan, error) {
	var days []string
	for _, p := range posts {
		if p.Origin != nil {
			days = append(days, pacificDay(*p.Origin))
		}
	}
	if len(days) == 0 {
		return nil, nil
	}
	s := &checkoutSpan{FromDay: slices.Min(days), ThroughDay: slices.Max(days), DaysMissing: []string{}, IncludesOwnTraffic: true}
	home, err := checkoutPace(tx)
	if err != nil {
		return nil, err
	}
	byDay := map[string]visitDay{}
	for _, d := range home.ByDay {
		byDay[d.Day] = d
	}
	from, err := time.Parse(time.DateOnly, s.FromDay)
	if err != nil {
		return nil, err
	}
	var visitors float64
	read := false
	var why content.MissingReason
	for t := from; t.Format(time.DateOnly) <= s.ThroughDay; t = t.AddDate(0, 0, 1) {
		day := t.Format(time.DateOnly)
		d, ok := byDay[day]
		if ok && d.Visitors != nil {
			visitors, read = visitors+*d.Visitors, true
			continue
		}
		s.DaysMissing = append(s.DaysMissing, day)
		r := content.MissingNotYetRead
		if ok {
			r = d.VisitorsMissing
		}
		if why == (content.MissingReason{}) || r == content.MissingNotYetRead {
			why = r
		}
	}
	if read {
		s.Visitors = &visitors
	} else {
		s.VisitorsMissing = why
	}
	return s, nil
}

func labelRead(tx *sql.Tx, batch, checkIn string, now time.Time) (labelsScreen, error) {
	c, _, err := readCheckIn(tx, batch, checkIn)
	if err != nil {
		return labelsScreen{}, err
	}
	out := labelsScreen{AsOf: when(&now), Batch: batch, CheckIn: c.Name, MinPosts: content.MinLabelGroup, Groups: []labelGroup{}, DimensionsSkipped: []skippedDimension{}, Calls: []callLine{}, CallRoute: batchRoute(batch, c.Name) + "/calls"}
	rows, err := store.LabelledNumbers(tx, c.Name)
	if err != nil {
		return out, err
	}
	pieces := map[string]map[content.Dimension]string{}
	for _, r := range rows {
		pieces[r.Piece] = r.Labels
	}
	names, _ := metricOrder()
	for _, d := range content.Dimensions {
		if v, same := sameEverywhere(pieces, d); same {
			out.DimensionsSkipped = append(out.DimensionsSkipped, skippedDimension{string(d), v})
			continue
		}
		posts := map[[2]string]int{}
		multiples := map[[2]string][]float64{}
		for _, r := range rows {
			if v, ok := r.Labels[d]; ok {
				k := [2]string{v, r.Metric}
				posts[k]++
				if r.Multiple != nil {
					multiples[k] = append(multiples[k], *r.Multiple)
				}
			}
		}
		keys := slices.Collect(maps.Keys(posts))
		slices.SortFunc(keys, func(a, b [2]string) int {
			if c := strings.Compare(a[0], b[0]); c != 0 {
				return c
			}
			return slices.Index(names, a[1]) - slices.Index(names, b[1])
		})
		for _, k := range keys {
			g := labelGroup{Dimension: string(d), Value: k[0], Metric: k[1], Posts: posts[k], Multiples: len(multiples[k])}
			switch {
			case g.Posts < content.MinLabelGroup:
				g.MedianMultipleMissing = content.MissingTooFew
			case g.Multiples == 0:
				g.MedianMultipleMissing = content.MissingNoBaseline
			case g.Multiples < content.MinLabelGroup:
				g.MedianMultipleMissing = content.MissingTooFew
			default:
				m := round(content.Median(multiples[k]))
				g.MedianMultiple = &m
			}
			out.Groups = append(out.Groups, g)
		}
	}
	calls, err := store.Calls(tx, batch)
	for _, call := range calls {
		if call.CheckIn == c.Name {
			out.Calls = append(out.Calls, line(call))
		}
	}
	return out, err
}

func sameEverywhere(pieces map[string]map[content.Dimension]string, d content.Dimension) (string, bool) {
	var first *string
	for _, labels := range pieces {
		v, ok := labels[d]
		if !ok {
			continue
		}
		if first != nil && v != *first {
			return "", false
		}
		first = &v
	}
	if first == nil {
		return "", false
	}
	return *first, true
}

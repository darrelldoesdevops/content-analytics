package page

import (
	"database/sql"
	"encoding/json"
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
	AsOf           *string       `json:"as_of"`
	Batch          string        `json:"batch"`
	CheckIn        string        `json:"check_in"`
	DueAt          *string       `json:"due_at"`
	PreviousBatch  *string       `json:"previous_batch"`
	Medians        []batchMedian `json:"medians"`
	CheckoutVisits *checkoutSpan `json:"checkout_visits"`
	Posts          []batchPost   `json:"posts"`
	Next           string        `json:"next"`
}

type batchMedian struct {
	Platform        string                `json:"platform"`
	Metric          string                `json:"metric"`
	Unit            content.Unit          `json:"unit"`
	Median          float64               `json:"median"`
	Posts           int                   `json:"posts"`
	Previous        *float64              `json:"previous"`
	PreviousMissing content.MissingReason `json:"previous_missing,omitzero"`
	PreviousPosts   int                   `json:"previous_posts"`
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
}

type labelGroup struct {
	Dimension             string                `json:"dimension"`
	Value                 string                `json:"value"`
	Metric                string                `json:"metric"`
	Posts                 int                   `json:"posts"`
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
	if out.Medians, err = medians(tx, batch, out.PreviousBatch, c.Name); err != nil {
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
	for _, p := range mine {
		bp, err := postRead(tx, p, c, now)
		if err != nil {
			return out, err
		}
		out.Posts = append(out.Posts, bp)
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
	mine, ok := first[batch]
	if !ok {
		return nil
	}
	var prev *string
	var at time.Time
	for b, t := range first {
		if t.Before(mine) && (prev == nil || t.After(at)) {
			name := b
			prev, at = &name, t
		}
	}
	return prev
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

func medians(tx *sql.Tx, batch string, prev *string, checkIn string) ([]batchMedian, error) {
	previous := ""
	if prev != nil {
		previous = *prev
	}
	rows, err := tx.Query(`
		SELECT pc.batch, p.platform, x.metric, x.value
		FROM multiples x JOIN posts p ON p.id = x.post_id JOIN pieces pc ON pc.id = p.piece_id
		WHERE x.check_in = ? AND pc.batch IN (?, ?)`, checkIn, batch, previous)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	values := map[[3]string][]float64{}
	for rows.Next() {
		var b, platform, metric string
		var v float64
		if err := rows.Scan(&b, &platform, &metric, &v); err != nil {
			return nil, err
		}
		k := [3]string{b, platform, metric}
		values[k] = append(values[k], v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	names, units := metricOrder()
	out := []batchMedian{}
	for _, pl := range content.Platforms {
		for _, m := range names {
			these := values[[3]string{batch, string(pl), m}]
			if len(these) == 0 {
				continue
			}
			row := batchMedian{Platform: string(pl), Metric: m, Unit: units[m], Median: round(content.Median(these)), Posts: len(these)}
			switch before := values[[3]string{previous, string(pl), m}]; {
			case prev == nil:
				row.PreviousMissing = content.MissingNoBaseline
			case len(before) == 0:
				row.PreviousMissing = content.MissingNotYetRead
			default:
				v := round(content.Median(before))
				row.Previous, row.PreviousPosts = &v, len(before)
			}
			out = append(out, row)
		}
	}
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
	s := &checkoutSpan{FromDay: slices.Min(days), ThroughDay: slices.Max(days), IncludesOwnTraffic: true}
	var visitors sql.NullFloat64
	var missing string
	err := tx.QueryRow(`
		WITH RECURSIVE d(day) AS (SELECT ?1 UNION ALL SELECT date(day, '+1 day') FROM d WHERE day < ?2),
		read AS (SELECT from_day, visitors FROM checkout_visits WHERE span = 'day' AND status = 'read')
		SELECT (SELECT sum(visitors) FROM read WHERE from_day BETWEEN ?1 AND ?2),
		       (SELECT json_group_array(day) FROM d WHERE day NOT IN (SELECT from_day FROM read))`, s.FromDay, s.ThroughDay).Scan(&visitors, &missing)
	if err != nil {
		return nil, err
	}
	s.Visitors, s.VisitorsMissing = nullable(visitors, content.MissingNotYetRead)
	return s, json.Unmarshal([]byte(missing), &s.DaysMissing)
}

func labelRead(tx *sql.Tx, batch, checkIn string, now time.Time) (labelsScreen, error) {
	c, _, err := readCheckIn(tx, batch, checkIn)
	if err != nil {
		return labelsScreen{}, err
	}
	out := labelsScreen{AsOf: when(&now), Batch: batch, CheckIn: c.Name, MinPosts: content.MinLabelGroup, Groups: []labelGroup{}, DimensionsSkipped: []skippedDimension{}}
	rows, err := store.LabelledMultiples(tx, c.Name)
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
		multiples := map[[2]string][]float64{}
		for _, r := range rows {
			if v, ok := r.Labels[d]; ok {
				k := [2]string{v, r.Metric}
				multiples[k] = append(multiples[k], r.Multiple)
			}
		}
		keys := slices.Collect(maps.Keys(multiples))
		slices.SortFunc(keys, func(a, b [2]string) int {
			if c := strings.Compare(a[0], b[0]); c != 0 {
				return c
			}
			return slices.Index(names, a[1]) - slices.Index(names, b[1])
		})
		for _, k := range keys {
			g := labelGroup{Dimension: string(d), Value: k[0], Metric: k[1], Posts: len(multiples[k])}
			if g.Posts < content.MinLabelGroup {
				g.MedianMultipleMissing = content.MissingTooFew
			} else {
				m := round(content.Median(multiples[k]))
				g.MedianMultiple = &m
			}
			out.Groups = append(out.Groups, g)
		}
	}
	return out, nil
}

func sameEverywhere(pieces map[string]map[content.Dimension]string, d content.Dimension) (string, bool) {
	var first *string
	for _, labels := range pieces {
		v, ok := labels[d]
		if !ok || (first != nil && v != *first) {
			return "", false
		}
		first = &v
	}
	if first == nil {
		return "", false
	}
	return *first, true
}

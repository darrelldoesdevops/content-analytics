package page

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"sort"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

type homeScreen struct {
	AsOf           *string      `json:"as_of"`
	CheckoutPace   pace         `json:"checkout_pace"`
	DueNow         []dueRead    `json:"due_now"`
	Upcoming       []dueRead    `json:"upcoming"`
	PastLimit      []dueRead    `json:"past_limit"`
	LatestBatch    *batchStatus `json:"latest_batch"`
	LastCall       *callLine    `json:"last_call"`
	LastPieces     []pieceLine  `json:"last_pieces"`
	SourcesSkipped []skipped    `json:"sources_skipped"`
}

type pace struct {
	FromDay                string                `json:"from_day"`
	ThroughDay             *string               `json:"through_day"`
	AsOf                   *string               `json:"as_of"`
	Visitors               *float64              `json:"visitors"`
	VisitorsMissing        content.MissingReason `json:"visitors_missing,omitzero"`
	Pageviews              *float64              `json:"pageviews"`
	PageviewsMissing       content.MissingReason `json:"pageviews_missing,omitzero"`
	GoalVisitors           int                   `json:"goal_visitors"`
	DaysCounted            *float64              `json:"days_counted"`
	DaysCountedMissing     content.MissingReason `json:"days_counted_missing,omitzero"`
	VisitorsPerDay         *float64              `json:"visitors_per_day"`
	VisitorsPerDayMissing  content.MissingReason `json:"visitors_per_day_missing,omitzero"`
	PageviewsPerDay        *float64              `json:"pageviews_per_day"`
	PageviewsPerDayMissing content.MissingReason `json:"pageviews_per_day_missing,omitzero"`
	Basis                  *string               `json:"basis"`
	DaysMissing            []string              `json:"days_missing"`
	IncludesOwnTraffic     bool                  `json:"includes_own_traffic"`
	Benchmark              *benchmark            `json:"benchmark"`
	ByDay                  []visitDay            `json:"by_day"`
}

type benchmark struct {
	Name      string       `json:"name"`
	AppliesTo string       `json:"applies_to,omitempty"`
	Low       float64      `json:"low"`
	High      *float64     `json:"high"`
	Unit      content.Unit `json:"unit"`
	AsWritten string       `json:"as_written"`
	Source    string       `json:"source"`
}

type visitDay struct {
	Day              string                `json:"day"`
	Visitors         *float64              `json:"visitors"`
	VisitorsMissing  content.MissingReason `json:"visitors_missing,omitzero"`
	Pageviews        *float64              `json:"pageviews"`
	PageviewsMissing content.MissingReason `json:"pageviews_missing,omitzero"`
}

type dueRead struct {
	Read    string  `json:"read"`
	Batch   string  `json:"batch,omitempty"`
	Post    string  `json:"post,omitempty"`
	Piece   string  `json:"piece,omitempty"`
	CheckIn string  `json:"check_in"`
	DueAt   *string `json:"due_at"`
	Route   string  `json:"route"`
	due     time.Time
}

type batchStatus struct {
	Batch    string         `json:"batch"`
	Pieces   int            `json:"pieces"`
	Posts    int            `json:"posts"`
	CheckIns []batchCheckIn `json:"check_ins"`
}

type batchCheckIn struct {
	CheckIn       string         `json:"check_in"`
	DueAt         *string        `json:"due_at"`
	PostsByStatus map[string]int `json:"posts_by_status"`
}

type pieceLine struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Batch     *string  `json:"batch"`
	PublishAt *string  `json:"publish_at"`
	Platforms []string `json:"platforms"`
	Route     string   `json:"route"`
	first     *time.Time
}

type skipped struct {
	Source            string                `json:"source"`
	SkippedOn         string                `json:"skipped_on"`
	Reason            string                `json:"reason"`
	LastReadOn        *string               `json:"last_read_on"`
	DaysUnread        *int                  `json:"days_unread"`
	DaysUnreadMissing content.MissingReason `json:"days_unread_missing,omitzero"`
}

const lastPieces = 10

func home(tx *sql.Tx, now time.Time) (homeScreen, error) {
	out := homeScreen{AsOf: when(&now), DueNow: []dueRead{}, Upcoming: []dueRead{}, PastLimit: []dueRead{}, LastPieces: []pieceLine{}, SourcesSkipped: []skipped{}}
	var err error
	if out.CheckoutPace, err = checkoutPace(tx); err != nil {
		return out, err
	}
	posts, err := store.Posts(tx, "")
	if err != nil {
		return out, err
	}
	if err := batchReads(tx, posts, now, &out); err != nil {
		return out, err
	}
	if err := packagingReads(tx, now, &out); err != nil {
		return out, err
	}
	byDue := func(l []dueRead) {
		sort.SliceStable(l, func(i, j int) bool { return l[i].due.Before(l[j].due) })
	}
	byDue(out.DueNow)
	byDue(out.Upcoming)
	byDue(out.PastLimit)
	if out.LatestBatch, err = latestBatch(tx, posts, now); err != nil {
		return out, err
	}
	if out.LastCall, err = lastCall(tx); err != nil {
		return out, err
	}
	if out.LastPieces, err = recentPieces(tx, posts); err != nil {
		return out, err
	}
	out.SourcesSkipped, err = sourcesSkipped(tx, now)
	return out, err
}

func checkoutPace(tx *sql.Tx) (pace, error) {
	p := pace{FromDay: pacificDay(content.CheckoutFrom), GoalVisitors: content.CheckoutGoal, DaysMissing: []string{}, IncludesOwnTraffic: true, ByDay: []visitDay{}}
	var b benchmark
	var high sql.NullFloat64
	var unit string
	err := tx.QueryRow(`SELECT name, low, high, unit, as_written, source FROM benchmarks WHERE name = 'checkout views'`).Scan(&b.Name, &b.Low, &high, &unit, &b.AsWritten, &b.Source)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, err
	}
	if err == nil {
		if b.Unit, err = content.ParseUnit(unit); err != nil {
			return p, err
		}
		if high.Valid {
			b.High = &high.Float64
		}
		p.Benchmark = &b
	}

	var through, asOf, basis, missing sql.NullString
	var visitors, pageviews sql.NullFloat64
	err = tx.QueryRow(`SELECT through_day, as_of, visitors, pageviews, basis, days_missing FROM checkout_visits WHERE span = 'since'`).
		Scan(&through, &asOf, &visitors, &pageviews, &basis, &missing)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return p, err
	}
	if through.Valid {
		p.ThroughDay = &through.String
	}
	if basis.Valid {
		p.Basis = &basis.String
	}
	if missing.Valid {
		if err := json.Unmarshal([]byte(missing.String), &p.DaysMissing); err != nil {
			return p, err
		}
	}
	p.Visitors, p.VisitorsMissing = nullable(visitors, content.MissingNotYetRead)
	p.Pageviews, p.PageviewsMissing = nullable(pageviews, content.MissingNotYetRead)
	p.DaysCountedMissing = content.MissingNotYetRead
	if asOf.Valid {
		end, err := time.Parse(time.RFC3339, asOf.String)
		if err != nil {
			return p, err
		}
		p.AsOf = when(&end)
		if days := end.Sub(content.CheckoutFrom).Hours()/24 - float64(len(p.DaysMissing)); days > 0 {
			d := round(days)
			p.DaysCounted, p.DaysCountedMissing = &d, content.MissingReason{}
			p.VisitorsPerDay, p.PageviewsPerDay = perDay(p.Visitors, days), perDay(p.Pageviews, days)
		}
	}
	if p.VisitorsPerDay == nil {
		p.VisitorsPerDayMissing = content.MissingNotYetRead
	}
	if p.PageviewsPerDay == nil {
		p.PageviewsPerDayMissing = content.MissingNotYetRead
	}

	rows, err := tx.Query(`SELECT from_day, visitors, pageviews, reason FROM checkout_visits WHERE span = 'day' ORDER BY from_day`)
	if err != nil {
		return p, err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var d visitDay
		var reason sql.NullString
		if err := rows.Scan(&d.Day, &visitors, &pageviews, &reason); err != nil {
			return p, err
		}
		why := content.MissingNotYetRead
		if reason.Valid {
			why = content.RefusedBy(reason.String)
		}
		d.Visitors, d.VisitorsMissing = nullable(visitors, why)
		d.Pageviews, d.PageviewsMissing = nullable(pageviews, why)
		p.ByDay = append(p.ByDay, d)
	}
	return p, rows.Err()
}

func nullable(v sql.NullFloat64, why content.MissingReason) (*float64, content.MissingReason) {
	if !v.Valid {
		return nil, why
	}
	return &v.Float64, content.MissingReason{}
}

func perDay(total *float64, days float64) *float64 {
	if total == nil {
		return nil
	}
	v := round(*total / days)
	return &v
}

func batchReads(tx *sql.Tx, posts []store.PostRow, now time.Time, out *homeScreen) error {
	called := map[[2]string]bool{}
	rows, err := tx.Query(`SELECT DISTINCT batch, check_in FROM calls`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var batch, checkIn string
		if err := rows.Scan(&batch, &checkIn); err != nil {
			return err
		}
		called[[2]string{batch, checkIn}] = true
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, batch := range batches(posts) {
		for _, c := range content.CheckIns {
			if c.ViewsOnly {
				continue
			}
			due := lastDue(posts, batch, c)
			if due == nil || called[[2]string{batch, c.Name}] {
				continue
			}
			r := dueRead{Read: "batch", Batch: batch, CheckIn: c.Name, DueAt: when(due), Route: batchRoute(batch, c.Name), due: *due}
			statuses, err := batchStatuses(tx, posts, batch, c, now)
			if err != nil {
				return err
			}
			switch checkInTiming(due, statuses, now) {
			case string(content.DueNow):
				out.DueNow = append(out.DueNow, r)
			case string(content.PastLimit):
				out.PastLimit = append(out.PastLimit, r)
			default:
				out.Upcoming = append(out.Upcoming, r)
			}
		}
	}
	return nil
}

func batchStatuses(tx *sql.Tx, posts []store.PostRow, batch string, c content.CheckIn, now time.Time) ([]string, error) {
	var out []string
	for _, p := range posts {
		if p.Batch != batch {
			continue
		}
		obs, err := store.Observations(tx, p.ID)
		if err != nil {
			return nil, err
		}
		status, _, _, _ := store.CheckInStatus(c, obs, now)
		out = append(out, status)
	}
	return out, nil
}

func checkInTiming(due *time.Time, statuses []string, now time.Time) string {
	switch {
	case due == nil:
		return content.MissingNoPublishTime.String()
	case now.Before(*due):
		return string(content.Upcoming)
	case anyRead(statuses):
		return string(content.DueNow)
	case pastLimit(statuses):
		return string(content.PastLimit)
	}
	return string(content.Upcoming)
}

func anyRead(statuses []string) bool {
	return slices.Contains(statuses, string(content.Read)) || slices.Contains(statuses, "partial")
}

func pastLimit(statuses []string) bool {
	limit := false
	for _, s := range statuses {
		switch s {
		case content.MissingPastLimit.String():
			limit = true
		case content.MissingNoPublishTime.String():
		default:
			return false
		}
	}
	return limit
}

func batches(posts []store.PostRow) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range posts {
		if p.Batch != "" && !seen[p.Batch] {
			seen[p.Batch] = true
			out = append(out, p.Batch)
		}
	}
	return out
}

func lastDue(posts []store.PostRow, batch string, c content.CheckIn) *time.Time {
	var due *time.Time
	for _, p := range posts {
		if p.Batch != batch || p.Origin == nil {
			continue
		}
		if d := c.SpanFrom(*p.Origin).Due; due == nil || d.After(*due) {
			due = &d
		}
	}
	return due
}

func packagingReads(tx *sql.Tx, now time.Time, out *homeScreen) error {
	rows, err := tx.Query(`
		SELECT o.post_id, p.piece_id, o.check_in, o.due_at
		FROM observations o JOIN posts p ON p.id = o.post_id
		WHERE p.platform = 'youtube' AND o.metric = 'thumbnail_impressions' AND o.status = 'read'`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var post, pieceID, checkIn, dueAt string
		if err := rows.Scan(&post, &pieceID, &checkIn, &dueAt); err != nil {
			return err
		}
		due, err := time.Parse(time.RFC3339, dueAt)
		if err != nil {
			return err
		}
		for _, c := range content.CheckIns {
			if c.Name == checkIn && !c.ViewsOnly && c.SpanDue(due).Counts(now) {
				out.DueNow = append(out.DueNow, dueRead{Read: "packaging", Post: post, Piece: pieceID, CheckIn: checkIn, DueAt: when(&due), Route: "/api/posts/" + url.PathEscape(post) + "/packaging/" + checkIn, due: due})
			}
		}
	}
	return rows.Err()
}

func latestBatch(tx *sql.Tx, posts []store.PostRow, now time.Time) (*batchStatus, error) {
	var latest string
	var newest *time.Time
	for _, p := range posts {
		if p.Batch != "" && p.Origin != nil && (newest == nil || p.Origin.After(*newest)) {
			latest, newest = p.Batch, p.Origin
		}
	}
	if latest == "" {
		return nil, nil
	}
	b := &batchStatus{Batch: latest}
	if err := tx.QueryRow(`SELECT count(*) FROM pieces WHERE batch = ?`, latest).Scan(&b.Pieces); err != nil {
		return nil, err
	}
	obs := map[string][]store.ObservationRow{}
	for _, p := range posts {
		if p.Batch != latest {
			continue
		}
		b.Posts++
		var err error
		if obs[p.ID], err = store.Observations(tx, p.ID); err != nil {
			return nil, err
		}
	}
	for _, c := range content.CheckIns {
		bc := batchCheckIn{CheckIn: c.Name, DueAt: when(lastDue(posts, latest, c)), PostsByStatus: map[string]int{}}
		for _, o := range obs {
			status, _, _, _ := store.CheckInStatus(c, o, now)
			bc.PostsByStatus[status]++
		}
		b.CheckIns = append(b.CheckIns, bc)
	}
	return b, nil
}

func recentPieces(tx *sql.Tx, posts []store.PostRow) ([]pieceLine, error) {
	rows, err := tx.Query(`SELECT id, name, batch FROM pieces`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []pieceLine
	for rows.Next() {
		var l pieceLine
		var batch sql.NullString
		if err := rows.Scan(&l.ID, &l.Name, &batch); err != nil {
			return nil, err
		}
		if batch.Valid {
			l.Batch = &batch.String
		}
		l.Platforms, l.Route = []string{}, "/api/pieces/"+url.PathEscape(l.ID)
		for _, p := range posts {
			if p.Piece != l.ID {
				continue
			}
			l.Platforms = append(l.Platforms, p.Platform)
			if p.Origin != nil && (l.first == nil || p.Origin.Before(*l.first)) {
				l.first = p.Origin
			}
		}
		l.PublishAt = when(l.first)
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].first, out[j].first
		switch {
		case a == nil || b == nil:
			return a != nil
		case !a.Equal(*b):
			return a.After(*b)
		default:
			return out[i].ID < out[j].ID
		}
	})
	if len(out) > lastPieces {
		out = out[:lastPieces]
	}
	return out, nil
}

func sourcesSkipped(tx *sql.Tx, now time.Time) ([]skipped, error) {
	rows, err := tx.Query(`
		SELECT d.source, d.pass_date, d.reason, d.last_read_on
		FROM daily_pass_sources d
		WHERE d.status = 'skipped' AND d.pass_date = (SELECT max(x.pass_date) FROM daily_pass_sources x WHERE x.source = d.source)
		ORDER BY d.source`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []skipped{}
	today, err := time.ParseInLocation(time.DateOnly, pacificDay(now), content.Pacific)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var s skipped
		var last sql.NullString
		if err := rows.Scan(&s.Source, &s.SkippedOn, &s.Reason, &last); err != nil {
			return nil, err
		}
		if !last.Valid {
			s.DaysUnreadMissing = content.MissingNotYetRead
			out = append(out, s)
			continue
		}
		s.LastReadOn = &last.String
		read, err := time.ParseInLocation(time.DateOnly, last.String, content.Pacific)
		if err != nil {
			return nil, err
		}
		days := max(0, int(today.Sub(read).Hours()/24+0.5))
		s.DaysUnread = &days
		out = append(out, s)
	}
	return out, rows.Err()
}

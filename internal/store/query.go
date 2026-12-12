package store

import (
	"database/sql"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

// Queryer is a *sql.DB or a *sql.Tx: the read helpers work inside one read
// transaction, so a page sees one moment of the store.
type Queryer interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

type PostRow struct {
	ID       string
	Piece    string
	Batch    string
	Platform string
	URL      string
	AgeFrom  string
	Origin   *time.Time
}

type ObservationRow struct {
	Post    string
	CheckIn string
	Metric  string
	Due     *time.Time
	Status  string
	Value   *float64
	ReadAt  *time.Time
	Age     *float64
	Kind    string
	Source  string
	RawPath string
	// PastLimitHours is set only for a late read.
	PastLimitHours *float64
}

func Posts(db Queryer, filter string) ([]PostRow, error) {
	rows, err := db.Query(`
		SELECT p.id, p.piece_id, COALESCE(pc.batch, ''), p.platform, COALESCE(p.url, ''), p.age_from,
		       CASE p.age_from WHEN 'published' THEN p.published_at WHEN 'planned' THEN p.planned_publish_at END
		FROM posts p JOIN pieces pc ON pc.id = p.piece_id
		WHERE ?1 = '' OR lower(?1) IN (lower(p.id), lower(p.piece_id), lower(pc.batch), lower(pc.name))
		ORDER BY p.piece_id, p.platform`, filter)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []PostRow
	for rows.Next() {
		var r PostRow
		var origin sql.NullString
		if err := rows.Scan(&r.ID, &r.Piece, &r.Batch, &r.Platform, &r.URL, &r.AgeFrom, &origin); err != nil {
			return nil, err
		}
		if r.Origin, err = parseStamp(origin); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func Observations(db Queryer, post string) ([]ObservationRow, error) {
	rows, err := db.Query(`
		SELECT o.post_id, o.check_in, o.metric, o.due_at, o.status, o.value, o.read_at, o.age_hours,
		       COALESCE(o.kind, ''), COALESCE(o.source, ''), COALESCE(o.raw_path, ''), o.as_of
		FROM observations o
		JOIN check_ins c ON c.name = o.check_in
		JOIN metrics m ON m.name = o.metric
		WHERE o.post_id = ?
		ORDER BY c.age_hours, m.rowid`, post)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ObservationRow
	for rows.Next() {
		var r ObservationRow
		var due, readAt, asOf sql.NullString
		var value, age sql.NullFloat64
		if err := rows.Scan(&r.Post, &r.CheckIn, &r.Metric, &due, &r.Status, &value, &readAt, &age, &r.Kind, &r.Source, &r.RawPath, &asOf); err != nil {
			return nil, err
		}
		if r.Due, err = parseStamp(due); err != nil {
			return nil, err
		}
		if r.ReadAt, err = parseStamp(readAt); err != nil {
			return nil, err
		}
		if value.Valid {
			r.Value = &value.Float64
		}
		if age.Valid {
			r.Age = &age.Float64
		}
		at, err := parseStamp(asOf)
		if err != nil {
			return nil, err
		}
		r.PastLimitHours = pastLimit(r.CheckIn, r.Due, at)
		out = append(out, r)
	}
	return out, rows.Err()
}

func pastLimit(checkIn string, due, asOf *time.Time) *float64 {
	if due == nil || asOf == nil {
		return nil
	}
	for _, c := range content.CheckIns {
		if c.Name == checkIn {
			return c.SpanDue(*due).HoursPastLimit(*asOf)
		}
	}
	return nil
}

type MultipleRow struct {
	CheckIn       string
	Metric        string
	PerView       bool
	Value         float64
	Baseline      *float64
	BaselinePosts int
	Multiple      *float64
	BaselineType  string
	// PastLimitHours is set when the number rests on a late read.
	PastLimitHours *float64
}

func Multiples(db Queryer, post string) ([]MultipleRow, error) {
	obs, err := Observations(db, post)
	if err != nil {
		return nil, err
	}
	late := map[[2]string]*float64{}
	for _, o := range obs {
		late[[2]string{o.CheckIn, o.Metric}] = o.PastLimitHours
	}
	numerators := map[string]string{}
	for _, pv := range content.PerViews() {
		numerators[string(pv.Name)] = string(pv.Of)
	}
	rows, err := db.Query(`
		SELECT x.check_in, x.metric, pv.name IS NOT NULL, x.value, x.baseline, x.baseline_posts, x.multiple, COALESCE(x.baseline_type, '')
		FROM multiples x
		JOIN check_ins c ON c.name = x.check_in
		LEFT JOIN metrics m ON m.name = x.metric
		LEFT JOIN per_view_metrics pv ON pv.name = x.metric
		WHERE x.post_id = ?
		ORDER BY c.age_hours, pv.rowid IS NOT NULL, m.rowid, pv.rowid`, post)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []MultipleRow
	for rows.Next() {
		var r MultipleRow
		var baseline, multiple sql.NullFloat64
		if err := rows.Scan(&r.CheckIn, &r.Metric, &r.PerView, &r.Value, &baseline, &r.BaselinePosts, &multiple, &r.BaselineType); err != nil {
			return nil, err
		}
		if baseline.Valid {
			r.Baseline = &baseline.Float64
		}
		if multiple.Valid {
			r.Multiple = &multiple.Float64
		}
		r.PastLimitHours = late[[2]string{r.CheckIn, r.Metric}]
		if of, ok := numerators[r.Metric]; ok {
			r.PastLimitHours = content.LatestPastLimit(late[[2]string{r.CheckIn, "views"}], late[[2]string{r.CheckIn, of}])
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CheckInStatus is one Post's state at one Check-in, from its Observations:
// read, partial, past limit, due, upcoming or no publish time. It also gives
// how many of the Check-in's numbers are read, out of those the Platform has.
func CheckInStatus(c content.CheckIn, obs []ObservationRow, now time.Time) (status string, read, exists int, due *time.Time) {
	for _, o := range obs {
		if o.CheckIn != c.Name {
			continue
		}
		due = o.Due
		if o.Status != string(content.NotOnPlatform) {
			exists++
		}
		if o.Status == string(content.Read) {
			read++
		}
	}
	switch {
	case due == nil:
		status = content.MissingNoPublishTime.String()
	case read == exists:
		status = "read"
	case read > 0:
		status = "partial"
	default:
		status = string(c.SpanDue(*due).At(now))
	}
	return status, read, exists, due
}

func parseStamp(s sql.NullString) (*time.Time, error) {
	if !s.Valid {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, s.String)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

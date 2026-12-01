package store

import (
	"database/sql"
	"time"
)

type PostRow struct {
	ID       string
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
}

// Posts lists the Posts whose id, Piece id, Piece name or Batch equals filter,
// ignoring case, or every Post when filter is empty.
func Posts(db *sql.DB, filter string) ([]PostRow, error) {
	rows, err := db.Query(`
		SELECT p.id, p.platform, COALESCE(p.url, ''), p.age_from,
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
		if err := rows.Scan(&r.ID, &r.Platform, &r.URL, &r.AgeFrom, &origin); err != nil {
			return nil, err
		}
		if r.Origin, err = parseStamp(origin); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Observations lists one Post's observations in Check-in order.
func Observations(db *sql.DB, post string) ([]ObservationRow, error) {
	rows, err := db.Query(`
		SELECT o.post_id, o.check_in, o.metric, o.due_at, o.status, o.value, o.read_at, o.age_hours,
		       COALESCE(o.kind, ''), COALESCE(o.source, ''), COALESCE(o.raw_path, '')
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
		var due, readAt sql.NullString
		var value, age sql.NullFloat64
		if err := rows.Scan(&r.Post, &r.CheckIn, &r.Metric, &due, &r.Status, &value, &readAt, &age, &r.Kind, &r.Source, &r.RawPath); err != nil {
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
		out = append(out, r)
	}
	return out, rows.Err()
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

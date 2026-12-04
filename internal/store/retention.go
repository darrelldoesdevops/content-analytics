package store

import (
	"database/sql"
	"fmt"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func insertRetention(tx *sql.Tx, points []raw.RetentionPoint, now string) error {
	for _, r := range points {
		if _, err := tx.Exec(`INSERT INTO retention_reads (link, check_in, elapsed_ratio, audience_watch_ratio, relative_retention_performance, as_of, read_at, raw_path, recorded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.URL, r.CheckIn, r.Elapsed, r.Watch, numberOrNull(r.Relative), recTime(r.AsOf), recTime(r.ReadAt), r.Path, now); err != nil {
			return fmt.Errorf("%s: %w", r.Path, err)
		}
	}
	return nil
}

func loadRetention(q queryer, p *raw.Parts) error {
	rows, err := q.Query(`SELECT link, check_in, elapsed_ratio, audience_watch_ratio, relative_retention_performance, as_of, read_at, raw_path FROM retention_reads ORDER BY id`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var r raw.RetentionPoint
		var relative sql.NullFloat64
		var asOf, readAt string
		if err := rows.Scan(&r.URL, &r.CheckIn, &r.Elapsed, &r.Watch, &relative, &asOf, &readAt, &r.Path); err != nil {
			return err
		}
		if relative.Valid {
			r.Relative = &relative.Float64
		}
		if r.AsOf, err = parseRec(asOf); err != nil {
			return err
		}
		if r.ReadAt, err = parseRec(readAt); err != nil {
			return err
		}
		p.Curves = append(p.Curves, r)
	}
	return rows.Err()
}

type curveKey struct {
	post    content.PostID
	checkIn string
}

func insertRetentionCurves(tx *sql.Tx, points []raw.RetentionPoint) error {
	latest := map[curveKey]raw.RetentionPoint{}
	for _, r := range points {
		k := curveKey{r.Post, r.CheckIn}
		if old, ok := latest[k]; !ok || !r.ReadAt.Before(old.ReadAt) {
			latest[k] = r
		}
	}
	for _, r := range points {
		l := latest[curveKey{r.Post, r.CheckIn}]
		if r.Path != l.Path {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO retention_curves (post_id, check_in, elapsed_ratio, audience_watch_ratio, relative_retention_performance, as_of, read_at, raw_path) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			string(r.Post), r.CheckIn, r.Elapsed, r.Watch, numberOrNull(r.Relative), stamp(r.AsOf), stamp(r.ReadAt), r.Path); err != nil {
			return fmt.Errorf("%s: %w", r.Path, err)
		}
	}
	return nil
}

// RetentionRead is the links and Check-ins that already have a retention
// curve, each as "<link> <check_in>". A curve covers fixed days, so a
// collector need not ask for it again.
func RetentionRead(db *sql.DB) (map[string]bool, error) {
	rows, err := db.Query(`SELECT DISTINCT link || ' ' || check_in FROM retention_reads`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	read := map[string]bool{}
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			return nil, err
		}
		read[key] = true
	}
	return read, rows.Err()
}

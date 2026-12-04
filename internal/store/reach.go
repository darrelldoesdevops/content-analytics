package store

import (
	"database/sql"
	"fmt"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func insertReach(tx *sql.Tx, reach []raw.Reach, now string) error {
	for _, r := range reach {
		var n int
		if err := tx.QueryRow(`SELECT count(*) FROM youtube_reach_reports WHERE report_id = ?`, r.Report).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO youtube_reach_reports (report_id, job_id, start_time, end_time, create_time, read_at, raw_path, recorded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			r.Report, r.Job, recTime(r.Start), recTime(r.End), recTime(r.Created), recTime(r.ReadAt), r.Path, now); err != nil {
			return fmt.Errorf("%s: reach report %s: %w", r.Path, r.Report, err)
		}
		for _, w := range r.Rows {
			if _, err := tx.Exec(`INSERT INTO youtube_reach_rows (report_id, day, video_id, traffic_source_type, traffic_source_detail, operating_system, device_type, impressions, ctr) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				r.Report, w.Day, w.Video, w.TrafficSourceType, w.TrafficSourceDetail, w.OperatingSystem, w.DeviceType, numberOrNull(w.Impressions), numberOrNull(w.CTR)); err != nil {
				return fmt.Errorf("%s: reach report %s: %w", r.Path, r.Report, err)
			}
		}
	}
	return nil
}

func loadReach(q queryer, p *raw.Parts) error {
	rows, err := q.Query(`SELECT report_id, job_id, start_time, end_time, create_time, read_at, raw_path FROM youtube_reach_reports ORDER BY rowid`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	index := map[string]int{}
	for rows.Next() {
		var r raw.Reach
		var times [4]string
		if err := rows.Scan(&r.Report, &r.Job, &times[0], &times[1], &times[2], &times[3], &r.Path); err != nil {
			return err
		}
		for i, dst := range []*time.Time{&r.Start, &r.End, &r.Created, &r.ReadAt} {
			if *dst, err = parseRec(times[i]); err != nil {
				return err
			}
		}
		index[r.Report] = len(p.Reach)
		p.Reach = append(p.Reach, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	cells, err := q.Query(`SELECT report_id, day, video_id, traffic_source_type, traffic_source_detail, operating_system, device_type, impressions, ctr FROM youtube_reach_rows ORDER BY id`)
	if err != nil {
		return err
	}
	defer func() { _ = cells.Close() }()
	for cells.Next() {
		var id string
		var w raw.ReachRow
		var impressions, ctr sql.NullFloat64
		if err := cells.Scan(&id, &w.Day, &w.Video, &w.TrafficSourceType, &w.TrafficSourceDetail, &w.OperatingSystem, &w.DeviceType, &impressions, &ctr); err != nil {
			return err
		}
		if impressions.Valid {
			w.Impressions = &impressions.Float64
		}
		if ctr.Valid {
			w.CTR = &ctr.Float64
		}
		r := &p.Reach[index[id]]
		r.Rows = append(r.Rows, w)
	}
	return cells.Err()
}

// KeptReach is the id of every reach report the store keeps.
func KeptReach(db *sql.DB) (map[string]bool, error) {
	var p raw.Parts
	err := loadReach(db, &p)
	kept := map[string]bool{}
	for _, r := range p.Reach {
		kept[r.Report] = true
	}
	return kept, err
}

package store

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func insertVisits(tx *sql.Tx, visits []raw.Visits, now string) error {
	for _, v := range visits {
		if _, err := tx.Exec(`INSERT INTO checkout_reads (span, endpoint, since_at, until_at, visitors, pageviews, vercel_since, reason, read_at, raw_path, recorded_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			string(v.Span), v.Endpoint, recTime(v.Since), recTime(v.Until), numberOrNull(v.Visitors), numberOrNull(v.Pageviews), nullable(v.VercelSince), nullable(v.Reason), recTime(v.ReadAt), v.Path, now); err != nil {
			return fmt.Errorf("%s: %w", v.Path, err)
		}
	}
	return nil
}

func loadVisits(q queryer, p *raw.Parts) error {
	rows, err := q.Query(`SELECT span, endpoint, since_at, until_at, visitors, pageviews, COALESCE(vercel_since, ''), COALESCE(reason, ''), read_at, raw_path FROM checkout_reads ORDER BY id`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var v raw.Visits
		var span, since, until, readAt string
		var visitors, pageviews sql.NullFloat64
		if err := rows.Scan(&span, &v.Endpoint, &since, &until, &visitors, &pageviews, &v.VercelSince, &v.Reason, &readAt, &v.Path); err != nil {
			return err
		}
		v.Span = raw.Span(span)
		if v.Since, err = parseRec(since); err != nil {
			return err
		}
		if v.Until, err = parseRec(until); err != nil {
			return err
		}
		if v.ReadAt, err = parseRec(readAt); err != nil {
			return err
		}
		if visitors.Valid {
			v.Visitors = &visitors.Float64
		}
		if pageviews.Valid {
			v.Pageviews = &pageviews.Float64
		}
		p.Visits = append(p.Visits, v)
	}
	return rows.Err()
}

// CheckoutDays are the Pacific days that already have a checkout read, or a
// refusal from Vercel that is kept as the reason the day stays missing.
func CheckoutDays(db *sql.DB) (map[string]bool, error) {
	rows, err := db.Query(`SELECT since_at FROM checkout_reads WHERE span = 'day'`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	days := map[string]bool{}
	for rows.Next() {
		var since string
		if err := rows.Scan(&since); err != nil {
			return nil, err
		}
		t, err := parseRec(since)
		if err != nil {
			return nil, err
		}
		days[day(t)] = true
	}
	return days, rows.Err()
}

func later(old *raw.Visits, v raw.Visits) bool { return old == nil || !v.ReadAt.Before(old.ReadAt) }

func insertCheckoutVisits(tx *sql.Tx, set raw.Set) error {
	last, latestRead := "", ""
	for _, r := range set.Runs {
		last = max(last, r.Date)
	}
	byDay := map[string]*raw.Visits{}
	refused := map[string]*raw.Visits{}
	var latestRange *raw.Visits
	for _, v := range set.Visits {
		latestRead = max(latestRead, day(v.ReadAt))
		switch {
		case v.Span == raw.DaySpan && v.Reason != "":
			if later(refused[v.Day()], v) {
				refused[v.Day()] = &v
			}
		case v.Span == raw.DaySpan:
			if later(byDay[v.Day()], v) {
				byDay[v.Day()] = &v
			}
		case v.Span == raw.SinceSpan:
			if later(latestRange, v) {
				latestRange = &v
			}
		}
	}
	last = max(last, latestRead)
	first := day(content.CheckoutFrom)
	if last <= first {
		return nil
	}

	const insert = `INSERT INTO checkout_visits (span, from_day, through_day, status, visitors, pageviews, as_of, basis, days_missing, goal_visitors, includes_own_traffic, reason, read_at, raw_path) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)`
	var visitors, pageviews *float64
	var readAt *time.Time
	missing := []string{}
	through := first
	for d := content.CheckoutFrom; day(d) < last; d = d.AddDate(0, 0, 1) {
		through = day(d)
		v, ok := byDay[through]
		if !ok {
			missing = append(missing, through)
			var reason any
			if r := refused[through]; r != nil {
				reason = r.Reason
			}
			if _, err := tx.Exec(insert, "day", through, through, "not_read", nil, nil, nil, nil, nil, nil, reason, nil, nil); err != nil {
				return err
			}
			continue
		}
		visitors, pageviews = add(visitors, v.Visitors), add(pageviews, v.Pageviews)
		if readAt == nil || v.ReadAt.After(*readAt) {
			readAt = &v.ReadAt
		}
		if _, err := tx.Exec(insert, "day", through, through, "read", numberOrNull(v.Visitors), numberOrNull(v.Pageviews), stamp(content.EndOfDay(d)), nil, nil, nil, nil, stamp(v.ReadAt), v.Path); err != nil {
			return err
		}
	}

	if r := latestRange; r != nil && day(r.ReadAt) == latestRead {
		_, err := tx.Exec(insert, "since", first, day(r.Until), "read", numberOrNull(r.Visitors), numberOrNull(r.Pageviews), stamp(r.Until), "vercel_count", "[]", content.CheckoutGoal, nil, stamp(r.ReadAt), r.Path)
		return err
	}
	gaps, err := json.Marshal(missing)
	if err != nil {
		return err
	}
	status, asOf, read := "not_read", any(nil), any(nil)
	if visitors != nil || pageviews != nil {
		end, _ := time.ParseInLocation(time.DateOnly, through, content.Pacific)
		status, asOf, read = "read", stamp(content.EndOfDay(end)), stamp(*readAt)
	}
	_, err = tx.Exec(insert, "since", first, through, status, numberOrNull(visitors), numberOrNull(pageviews), asOf, "sum_of_days", string(gaps), content.CheckoutGoal, nil, read, nil)
	return err
}

func add(sum, n *float64) *float64 {
	if n == nil {
		return sum
	}
	total := *n
	if sum != nil {
		total += *sum
	}
	return &total
}

func numberOrNull(n *float64) any {
	if n == nil {
		return nil
	}
	return *n
}

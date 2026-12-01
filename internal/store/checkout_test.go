package store

import (
	"bytes"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func num(v float64) *float64 { return &v }

func dayVisits(day string, visitors, pageviews float64, at time.Time) raw.Visits {
	d, _ := time.ParseInLocation(time.DateOnly, day, content.Pacific)
	return raw.Visits{Span: raw.DaySpan, Endpoint: raw.Aggregate, Since: d, Until: content.EndOfDay(d).Add(-time.Millisecond), Visitors: num(visitors), Pageviews: num(pageviews), ReadAt: at, Path: "raw/checkout/" + at.In(content.Pacific).Format(time.DateOnly) + "/090000-visits.json"}
}

func sinceVisits(visitors, pageviews float64, at time.Time) raw.Visits {
	return raw.Visits{Span: raw.SinceSpan, Endpoint: raw.Count, Since: content.CheckoutFrom, Until: at, Visitors: num(visitors), Pageviews: num(pageviews), ReadAt: at, Path: "raw/checkout/" + at.In(content.Pacific).Format(time.DateOnly) + "/090000-visits.json"}
}

type visitRow struct {
	span, from, through, status string
	visitors, pageviews         sql.NullFloat64
	basis, missing              sql.NullString
	goal                        sql.NullInt64
	own                         int
}

func visitRows(t *testing.T, db *sql.DB) map[string]visitRow {
	t.Helper()
	rows, err := db.Query(`SELECT span, from_day, through_day, status, visitors, pageviews, basis, days_missing, goal_visitors, includes_own_traffic FROM checkout_visits`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]visitRow{}
	for rows.Next() {
		var r visitRow
		if err := rows.Scan(&r.span, &r.from, &r.through, &r.status, &r.visitors, &r.pageviews, &r.basis, &r.missing, &r.goal, &r.own); err != nil {
			t.Fatal(err)
		}
		key := r.from
		if r.span == "since" {
			key = "since"
		}
		out[key] = r
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestCheckoutVisits(t *testing.T) {
	nov27 := time.Date(2026, 11, 27, 9, 0, 0, 0, content.Pacific)
	first := []raw.Visits{
		dayVisits("2026-11-23", 30, 41, nov27),
		dayVisits("2026-11-24", 22, 25, nov27),
		dayVisits("2026-11-26", 18, 20, nov27),
		sinceVisits(75, 92, nov27),
	}

	t.Run("each day since November 23 is read or stays missing, and the range counts toward the goal", func(t *testing.T) {
		_, db := recordStore(t)
		if _, err := Write(db, Change{Parts: raw.Parts{Visits: first}}, nov27); err != nil {
			t.Fatal(err)
		}
		got := visitRows(t, db)
		if len(got) != 5 {
			t.Fatalf("want 4 days and the range, got %+v", got)
		}
		if d := got["2026-11-23"]; d.status != "read" || d.visitors.Float64 != 30 || d.pageviews.Float64 != 41 || d.through != "2026-11-23" || d.own != 1 {
			t.Errorf("November 23: %+v", d)
		}
		if d := got["2026-11-25"]; d.status != "not_read" || d.visitors.Valid || d.pageviews.Valid {
			t.Errorf("an unread day must stay missing, never 0: %+v", d)
		}
		s := got["since"]
		if s.status != "read" || s.basis.String != "vercel_count" || s.visitors.Float64 != 75 || s.pageviews.Float64 != 92 || s.goal.Int64 != content.CheckoutGoal || s.missing.String != "[]" || s.from != "2026-11-23" || s.through != "2026-11-27" || s.own != 1 {
			t.Errorf("since November 23: %+v", s)
		}
	})

	t.Run("once the range is out of reach the total sums the days and names the ones it lacks", func(t *testing.T) {
		_, db := recordStore(t)
		if _, err := Write(db, Change{Parts: raw.Parts{Visits: first}}, nov27); err != nil {
			t.Fatal(err)
		}
		nov28 := nov27.AddDate(0, 0, 1)
		if _, err := Write(db, Change{Parts: raw.Parts{Visits: []raw.Visits{dayVisits("2026-11-27", 10, 12, nov28)}}}, nov28); err != nil {
			t.Fatal(err)
		}
		s := visitRows(t, db)["since"]
		if s.status != "read" || s.basis.String != "sum_of_days" || s.visitors.Float64 != 80 || s.pageviews.Float64 != 98 || s.missing.String != `["2026-11-25"]` || s.through != "2026-11-27" {
			t.Errorf("since November 23 summed: %+v", s)
		}
	})

	t.Run("a day Vercel refused stays missing with the reason, and is not asked again", func(t *testing.T) {
		_, db := recordStore(t)
		r := dayVisits("2026-11-25", 0, 0, nov27)
		r.Endpoint, r.Visitors, r.Pageviews, r.Reason = raw.Count, nil, nil, "Vercel answered 402 payment_required: Upgrade"
		if _, err := Write(db, Change{Parts: raw.Parts{Visits: append(first, r)}}, nov27); err != nil {
			t.Fatal(err)
		}
		var status, reason string
		if err := db.QueryRow(`SELECT status, reason FROM checkout_visits WHERE span = 'day' AND from_day = '2026-11-25'`).Scan(&status, &reason); err != nil || status != "not_read" || reason != r.Reason {
			t.Fatalf("November 25: %s %q (%v)", status, reason, err)
		}
		days, err := CheckoutDays(db)
		if err != nil || !days["2026-11-25"] {
			t.Fatalf("days %v (%v)", days, err)
		}
	})

	t.Run("CheckoutDays names the days already read", func(t *testing.T) {
		_, db := recordStore(t)
		if _, err := Write(db, Change{Parts: raw.Parts{Visits: first}}, nov27); err != nil {
			t.Fatal(err)
		}
		days, err := CheckoutDays(db)
		if err != nil {
			t.Fatal(err)
		}
		if len(days) != 3 || !days["2026-11-23"] || !days["2026-11-24"] || !days["2026-11-26"] || days["2026-11-25"] {
			t.Fatalf("days %v", days)
		}
	})

	t.Run("checkout reads are insert-only and survive a dump", func(t *testing.T) {
		_, db := recordStore(t)
		if _, err := Write(db, Change{Parts: raw.Parts{Visits: first}}, nov27); err != nil {
			t.Fatal(err)
		}
		for _, stmt := range []string{`UPDATE checkout_reads SET visitors = 0`, `DELETE FROM checkout_reads`} {
			if _, err := db.Exec(stmt); err == nil || !strings.Contains(err.Error(), "insert-only") {
				t.Errorf("%s: want insert-only refusal, got %v", stmt, err)
			}
		}
		dump, err := Dump(db)
		if err != nil {
			t.Fatal(err)
		}
		if n := bytes.Count(dump, []byte("INSERT INTO checkout_reads ")); n != 4 {
			t.Fatalf("dump holds %d checkout reads, want 4", n)
		}
	})

	t.Run("a read with no number is refused", func(t *testing.T) {
		_, db := recordStore(t)
		v := dayVisits("2026-11-23", 1, 1, nov27)
		v.Visitors, v.Pageviews = nil, nil
		if _, err := Write(db, Change{Parts: raw.Parts{Visits: []raw.Visits{v}}}, nov27); err == nil {
			t.Fatal("a checkout read with no number was written")
		}
	})
}

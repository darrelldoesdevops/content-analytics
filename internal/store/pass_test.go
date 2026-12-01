package store

import (
	"database/sql"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
)

func builtFrom(t *testing.T, set raw.Set) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	if _, err := Build(db, set); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestPassTables(t *testing.T) {
	t.Run("a skipped source keeps its reason and days unread", func(t *testing.T) {
		at := time.Date(2026, 1, 13, 9, 0, 0, 0, content.Pacific)
		db := builtFrom(t, raw.Set{Runs: []runs.Record{
			{Date: "2026-01-09", StartedAt: at, FinishedAt: at, Sources: []runs.Source{{Source: "tiktok", Status: runs.Read, LastReadOn: "2026-01-09"}}},
			{Date: "2026-01-13", StartedAt: at, FinishedAt: at, Sources: []runs.Source{
				{Source: "fake", Status: runs.Read, LastReadOn: "2026-01-13", Listed: 4, Reads: 5, Archived: []string{"a", "b"}},
				{Source: "tiktok", Status: runs.Skipped, Reason: "expired login", LastReadOn: "2026-01-09"},
				{Source: "instagram", Status: runs.Skipped, Reason: "expired login"},
			}},
		}})
		var reason string
		var days sql.NullInt64
		if err := db.QueryRow(`SELECT reason, days_unread FROM daily_pass_sources WHERE pass_date = '2026-01-13' AND source = 'tiktok' AND status = 'skipped'`).Scan(&reason, &days); err != nil {
			t.Fatal(err)
		}
		if reason != "expired login" || !days.Valid || days.Int64 != 4 {
			t.Fatalf("tiktok skipped %q with %v days unread, want expired login and 4", reason, days)
		}
		if err := db.QueryRow(`SELECT days_unread FROM daily_pass_sources WHERE pass_date = '2026-01-13' AND source = 'instagram'`).Scan(&days); err != nil || days.Valid {
			t.Fatalf("a source never read has NULL days unread, got %v %v", days, err)
		}
		var raws int
		var r sql.NullString
		if err := db.QueryRow(`SELECT raw_reads + 10 * archived_responses, reason FROM daily_pass_sources WHERE pass_date = '2026-01-13' AND source = 'fake'`).Scan(&raws, &r); err != nil || raws != 25 || r.Valid {
			t.Fatalf("fake read row: %d raw reads, reason %v, %v", raws, r, err)
		}
	})

	t.Run("account totals keep their Platform and days", func(t *testing.T) {
		day := time.Date(2026, 1, 12, 0, 0, 0, 0, content.Pacific)
		at := time.Date(2026, 1, 13, 9, 0, 0, 0, content.Pacific)
		db := builtFrom(t, raw.Set{Totals: []raw.AccountTotal{
			{Platform: content.TikTok, Metric: "net_follows", Value: -3, From: day.AddDate(0, 0, -6), Through: day, ReadAt: at, Source: content.API, Path: "raw/fake/2026-01-13/090000-list.json"},
		}})
		var from, through, readAt string
		var value float64
		if err := db.QueryRow(`SELECT from_day, through_day, value, read_at FROM account_totals WHERE platform = 'tiktok' AND metric = 'net_follows'`).Scan(&from, &through, &value, &readAt); err != nil {
			t.Fatal(err)
		}
		if from != "2026-01-06" || through != "2026-01-12" || value != -3 || readAt != "2026-01-13T17:00:00Z" {
			t.Fatalf("got %s..%s %v at %s", from, through, value, readAt)
		}
	})
}

package runs

import (
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestRecords(t *testing.T) {
	start := time.Date(2026, 1, 13, 9, 0, 0, 0, content.Pacific)
	day := Day(start)

	t.Run("a day's record folds from its attempts", func(t *testing.T) {
		noon := start.Add(3 * time.Hour)
		evening := start.Add(9 * time.Hour)
		attempts := []Attempt{
			{At: start, PassStarted: start, Pass: FullPass, Source: Source{Source: "tiktok", Status: Skipped, Reason: "expired login", LastReadOn: "2026-01-10"}},
			{At: start, PassStarted: start, Pass: FullPass, Source: Source{Source: "fake", Status: Read, LastReadOn: day, Due: []DueRead{{Post: "a", CheckIn: "7d"}}, Archived: []string{"r1"}}},
			{At: noon, PassStarted: noon, Pass: RetryPass, Source: Source{Source: "tiktok", Status: Read, LastReadOn: day, Listed: 2}},
			{At: evening, PassStarted: evening, Pass: LateReads, Source: Source{Source: "fake", Status: Read, LastReadOn: day, Due: []DueRead{{Post: "b", CheckIn: "24h"}}, Archived: []string{"r2"}}},
		}
		r := Fold(day, start, start.Add(time.Minute), attempts)
		if len(r.Sources) != 2 || r.Sources[0].Status != Read || r.Sources[0].Listed != 2 || r.Sources[0].Reason != "" {
			t.Fatalf("tiktok after its retry: %+v", r.Sources)
		}
		if f := r.Sources[1]; len(f.Due) != 2 || len(f.Archived) != 2 {
			t.Fatalf("fake after late reads: %+v", f)
		}
		if len(r.ShortPasses) != 2 || len(r.Attempts) != 4 {
			t.Fatalf("short passes %v, attempts %d", r.ShortPasses, len(r.Attempts))
		}
	})

	t.Run("last read day comes from earlier records", func(t *testing.T) {
		recs := []Record{
			{Date: "2026-01-09", Sources: []Source{{Source: "tiktok", Status: Read, LastReadOn: "2026-01-09"}}},
			{Date: "2026-01-11", Sources: []Source{{Source: "tiktok", Status: Read, LastReadOn: "2026-01-11"}, {Source: "fake", Status: Skipped, Reason: "x"}}},
			{Date: "2026-01-12", Sources: []Source{{Source: "tiktok", Status: Skipped, Reason: "expired login", LastReadOn: "2026-01-11"}}},
		}
		if got := LastRead(recs, "tiktok"); got != "2026-01-11" {
			t.Fatalf("tiktok last read %q", got)
		}
		if got := LastRead(recs, "fake"); got != "" {
			t.Fatalf("fake was never read, got %q", got)
		}
	})

	t.Run("days unread counts whole Pacific days", func(t *testing.T) {
		s := Source{Source: "tiktok", Status: Skipped, LastReadOn: "2026-01-09"}
		if n, ok := s.DaysUnread("2026-01-13"); !ok || n != 4 {
			t.Fatalf("days unread %d %v, want 4", n, ok)
		}
		if _, ok := (Source{Status: Skipped}).DaysUnread("2026-01-13"); ok {
			t.Fatal("a source never read has no days unread")
		}
	})

	t.Run("a record with a bad status is refused", func(t *testing.T) {
		if err := (Record{Date: "2026-01-13", Sources: []Source{{Source: "x", Status: "maybe"}}}).Validate(); err == nil || !strings.Contains(err.Error(), "maybe") {
			t.Fatalf("want a status error, got %v", err)
		}
		if err := (Record{Date: "2026-01-13", Sources: []Source{{Source: "x", Status: Skipped}}}).Validate(); err == nil {
			t.Fatal("a skip with no reason passed")
		}
	})
}

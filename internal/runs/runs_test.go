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

	t.Run("an encoded record decodes back", func(t *testing.T) {
		r := Record{Date: day, StartedAt: start, FinishedAt: start.Add(time.Minute), Sources: []Source{
			{Source: "fake", Status: Read, LastReadOn: day, Listed: 3, NewPosts: []string{"youtubeb1-youtube"},
				Due: []DueRead{{Post: "t01-A2-tiktok", CheckIn: "7d"}}, RawReads: []string{"raw/fake/2026-01-13/090000-read.json"}},
			{Source: "tiktok", Status: Skipped, Reason: "expired login"},
		}}
		r.Attempts = []Attempt{{At: start, Pass: FullPass, Source: r.Sources[1]}}
		b, err := Encode(r)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "\n") {
			t.Fatalf("encoded record is not one line: %s", b)
		}
		got, err := Decode(b, "run_records/"+day)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Sources) != 2 || got.Sources[1].Reason != "expired login" || got.Sources[0].Due[0].CheckIn != "7d" || got.Attempts[0].Pass != FullPass {
			t.Fatalf("decoded %+v", got)
		}
		if !got.FinishedAt.Equal(r.FinishedAt) {
			t.Fatalf("finished_at %v, want %v", got.FinishedAt, r.FinishedAt)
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
		if _, err := Decode([]byte(`{"date":"2026-01-13","sources":[{"source":"x","status":"maybe"}]}`), "x"); err == nil || !strings.Contains(err.Error(), "maybe") {
			t.Fatalf("want a status error, got %v", err)
		}
		if _, err := Encode(Record{Date: "2026-01-13", Sources: []Source{{Source: "x", Status: Skipped}}}); err == nil {
			t.Fatal("a skip with no reason was encoded")
		}
	})
}

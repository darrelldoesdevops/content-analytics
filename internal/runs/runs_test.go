package runs

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestRecords(t *testing.T) {
	start := time.Date(2026, 1, 13, 9, 0, 0, 0, content.Pacific)
	day := Day(start)

	t.Run("a written record loads back", func(t *testing.T) {
		data := t.TempDir()
		r := Record{Date: day, StartedAt: start, FinishedAt: start.Add(time.Minute), Sources: []Source{
			{Source: "fake", Status: Read, LastReadOn: day, Listed: 3, NewPosts: []string{"youtubeb1-youtube"},
				Due: []DueRead{{Post: "t01-A2-tiktok", CheckIn: "7d"}}, RawReads: []string{"raw/fake/2026-01-13/090000-read.json"}},
			{Source: "tiktok", Status: Skipped, Reason: "expired login"},
		}}
		rel, err := Write(data, r)
		if err != nil {
			t.Fatal(err)
		}
		if rel != "runs/2026-01-13.json" {
			t.Fatalf("wrote %s", rel)
		}
		got, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != 1 || len(got[0].Sources) != 2 || got[0].Sources[1].Reason != "expired login" || got[0].Sources[0].Due[0].CheckIn != "7d" {
			t.Fatalf("loaded %+v", got)
		}
		if !got[0].FinishedAt.Equal(r.FinishedAt) {
			t.Fatalf("finished_at %v, want %v", got[0].FinishedAt, r.FinishedAt)
		}
	})

	t.Run("a day with a record is finished", func(t *testing.T) {
		data := t.TempDir()
		if _, ok, err := Finished(data, start); err != nil || ok {
			t.Fatalf("empty data: finished=%v %v", ok, err)
		}
		if _, err := Write(data, Record{Date: day, StartedAt: start, FinishedAt: start}); err != nil {
			t.Fatal(err)
		}
		r, ok, err := Finished(data, start.Add(14*time.Hour))
		if err != nil || !ok || r.Date != day {
			t.Fatalf("same Pacific day: %+v finished=%v %v", r, ok, err)
		}
		if _, ok, _ := Finished(data, start.Add(15*time.Hour)); ok {
			t.Fatal("the next Pacific day counts as finished")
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

	t.Run("a record that does not parse is refused", func(t *testing.T) {
		data := t.TempDir()
		if err := os.MkdirAll(filepath.Join(data, "runs"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(data, "runs", "2026-01-13.json"), []byte(`{"date":"2026-01-13","sources":[{"source":"x","status":"maybe"}]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(data); err == nil || !strings.Contains(err.Error(), "maybe") {
			t.Fatalf("want a status error, got %v", err)
		}
	})
}

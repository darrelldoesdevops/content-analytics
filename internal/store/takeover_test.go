package store

import (
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func TestReplaceNeedsARecordThatPutsTogether(t *testing.T) {
	at := time.Date(2026, 1, 7, 17, 30, 0, 0, content.Pacific)
	for _, c := range []struct {
		name, readAt, link, says string
	}{
		{"a stored time that does not parse", "not a time", "https://example.com/tiktok/a1", "not a time"},
		{"a stored read of a link no Post has", recTime(at), "https://example.com/tiktok/nowhere", "no Post has the link https://example.com/tiktok/nowhere"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, db := recordStore(t)
			res, err := db.Exec(`INSERT INTO raw_reads (link, kind, source, read_at, as_of, raw_path, recorded_at) VALUES (?, 'poll', 'api', ?, ?, 'raw/fake/2026-01-07/bad.json', ?)`, c.link, c.readAt, recTime(at), recTime(at))
			if err != nil {
				t.Fatal(err)
			}
			id, err := res.LastInsertId()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(`INSERT INTO raw_read_numbers (read_id, metric, value) VALUES (?, 'views', 5)`, id); err != nil {
				t.Fatal(err)
			}
			fix := manualRead("t01-A1", content.TikTok, 9, at, "raw/manual/2026-01-07/fix.json", "raw/manual/2026-01-07/gone.json")
			if _, err := Write(db, Change{Parts: raw.Parts{Reads: []raw.Read{fix}}}, at); err == nil || !strings.Contains(err.Error(), c.says) {
				t.Fatalf("want an error saying %q, got %v", c.says, err)
			}
		})
	}
}

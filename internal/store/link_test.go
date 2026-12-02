package store

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func TestMovedReads(t *testing.T) {
	at := time.Date(2026, 1, 7, 9, 0, 0, 0, content.Pacific)
	url := "https://example.com/instagram/s1"
	published := time.Date(2026, 1, 5, 17, 5, 0, 0, content.Pacific)
	listed := raw.Listed{Platform: content.Instagram, Key: "s1", URL: url, PublishedAt: &published, Path: "raw/fake/2026-01-06/list.json"}
	link := func(piece content.PieceID, by raw.LinkSource, when time.Time, path string) raw.Link {
		return raw.Link{Piece: piece, Platform: content.Instagram, URL: url, Source: by, EnteredAt: when, Path: path}
	}
	fresh := func(t *testing.T, first raw.Parts) *sql.DB {
		t.Helper()
		_, db := recordStore(t)
		if _, err := Write(db, Change{Parts: first}, at); err != nil {
			t.Fatal(err)
		}
		return db
	}
	refused := func(t *testing.T, db *sql.DB, c Change) {
		t.Helper()
		if _, err := Write(db, c, at); err == nil || !strings.Contains(err.Error(), "no recorded link moved") {
			t.Fatalf("want a refusal, got %v", err)
		}
	}

	t.Run("a read of the Piece a listing made moves only with a link", func(t *testing.T) {
		db := fresh(t, raw.Parts{Listed: []raw.Listed{listed}, Reads: []raw.Read{manualRead("instagrams1", content.Instagram, 12, at, "raw/manual/2026-01-07/a.json", "")}})
		move := manualRead("t01-A1", content.Instagram, 12, at.Add(time.Hour), "raw/manual/2026-01-07/b.json", "raw/manual/2026-01-07/a.json")
		refused(t, db, Change{Parts: raw.Parts{Reads: []raw.Read{move}}})
		if _, err := Write(db, Change{Parts: raw.Parts{Links: []raw.Link{link("t01-A1", raw.ByHand, at.Add(time.Hour), "raw/link/l1.json")}, Reads: []raw.Read{move}}}, at); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a read of a planned-time match moves to the Post that takes the link over", func(t *testing.T) {
		db := fresh(t, raw.Parts{Listed: []raw.Listed{listed}, Links: []raw.Link{link("t01-A1", raw.PlannedTime, at, "raw/link/m.json")}, Reads: []raw.Read{manualRead("t01-A1", content.Instagram, 7, at, "raw/manual/2026-01-07/c.json", "")}})
		move := manualRead("t01-A2", content.Instagram, 7, at.Add(time.Hour), "raw/manual/2026-01-07/d.json", "raw/manual/2026-01-07/c.json")
		if _, err := Write(db, Change{Parts: raw.Parts{Links: []raw.Link{link("t01-A2", raw.ByHand, at.Add(time.Hour), "raw/link/l2.json")}, Reads: []raw.Read{move}}}, at); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a link does not move reads of a Post that held it by hand", func(t *testing.T) {
		db := fresh(t, raw.Parts{Links: []raw.Link{link("t01-A1", raw.ByHand, at, "raw/link/h.json")}, Reads: []raw.Read{manualRead("t01-A1", content.Instagram, 7, at, "raw/manual/2026-01-07/e.json", "")}})
		move := manualRead("t01-A2", content.Instagram, 7, at.Add(time.Hour), "raw/manual/2026-01-07/f.json", "raw/manual/2026-01-07/e.json")
		refused(t, db, Change{Parts: raw.Parts{Links: []raw.Link{link("t01-A2", raw.ByHand, at.Add(time.Hour), "raw/link/l3.json")}, Reads: []raw.Read{move}}})
	})
}

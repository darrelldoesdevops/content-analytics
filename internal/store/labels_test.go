package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func registered(t *testing.T) string {
	t.Helper()
	data := dataWithSheet(t)
	if _, err := raw.Register(data, "../../testdata/t01/pieces.json", "../../testdata/labels.yaml", now); err != nil {
		t.Fatal(err)
	}
	return data
}

func labelRows(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.Query(`SELECT piece_id, job, topic, format, look, opening, call_to_action, tactic, raw_path FROM piece_labels ORDER BY piece_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var id, path string
		var cols [7]sql.NullString
		if err := rows.Scan(&id, &cols[0], &cols[1], &cols[2], &cols[3], &cols[4], &cols[5], &cols[6], &path); err != nil {
			t.Fatal(err)
		}
		line := id
		for _, c := range cols {
			if c.Valid {
				line += fmt.Sprintf(" %q", c.String)
			} else {
				line += " NULL"
			}
		}
		out = append(out, line+" "+path)
	}
	return out
}

func TestPieceLabels(t *testing.T) {
	t.Run("stores every Piece's Labels and Tactic", func(t *testing.T) {
		got := labelRows(t, rebuilt(t, registered(t)))
		path := "raw/labels/2026-01-20/t01-20260120T170000Z-pieces.json"
		want := []string{
			`t01-A1 "growth" "containers-kubernetes-linux" "this-vs-that" "talking-head" "question" "curiosity" "Name the error message before showing the fix" ` + path,
			`t01-A2 "trust" "help-desk-to-devops" "what-i-got-wrong" "whiteboard" "teaser" "none" "Draw the ticket queue on the whiteboard" ` + path,
			`t01-A3 "sales" NULL NULL NULL NULL "direct-destination" NULL ` + path,
		}
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("piece_labels:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})

	t.Run("a Piece only in pieces.json gets its Piece and Post", func(t *testing.T) {
		db := rebuilt(t, registered(t))
		var batch, name, url, from string
		err := db.QueryRow(`SELECT pc.batch, pc.name, p.url, p.age_from FROM pieces pc JOIN posts p ON p.piece_id = pc.id WHERE pc.id = 't01-A3'`).Scan(&batch, &name, &url, &from)
		if err != nil || batch != "t01" || name != "A3" || url != "https://example.com/youtube/a3" || from != "unknown" {
			t.Fatalf("A3: %q %q %q %q %v", batch, name, url, from, err)
		}
	})

	t.Run("refuses an empty string", func(t *testing.T) {
		db := memoryStore(t)
		if _, err := db.Exec(`INSERT INTO pieces VALUES ('t01-A1', 't01', 'A1')`); err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(`INSERT INTO piece_labels (piece_id, topic, raw_path) VALUES ('t01-A1', '', 'x')`); err == nil {
			t.Fatal("an empty Label was stored; a missing one must be NULL")
		}
	})

	t.Run("from nothing is the same table", func(t *testing.T) {
		data := registered(t)
		first := labelRows(t, rebuilt(t, data))
		if err := os.Remove(filepath.Join(data, File)); err != nil {
			t.Fatal(err)
		}
		second := labelRows(t, rebuilt(t, data))
		if len(first) != 3 || strings.Join(first, "\n") != strings.Join(second, "\n") {
			t.Fatalf("first:\n%s\nsecond:\n%s", strings.Join(first, "\n"), strings.Join(second, "\n"))
		}
	})
}

package store

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func TestCTADeliveryStored(t *testing.T) {
	data := t.TempDir()
	if _, err := raw.Register(data, "../../testdata/t04/pieces.json", "../../testdata/labels.yaml", now); err != nil {
		t.Fatal(err)
	}
	db := rebuilt(t, data)
	want := "t04-C1 spoken\nt04-C2 card\nt04-C3 spoken-and-card\nt04-C4 none\nt04-C5 NULL"
	for _, table := range []string{"piece_labels", "registered_pieces"} {
		rows, err := db.Query(`SELECT piece_id, cta_delivery FROM ` + table + ` ORDER BY piece_id`)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for rows.Next() {
			var id string
			var v sql.NullString
			if err := rows.Scan(&id, &v); err != nil {
				t.Fatal(err)
			}
			if !v.Valid {
				v.String = "NULL"
			}
			got = append(got, id+" "+v.String)
		}
		_ = rows.Close()
		if strings.Join(got, "\n") != want {
			t.Errorf("%s:\n%s\nwant:\n%s", table, strings.Join(got, "\n"), want)
		}
	}
	labels, err := Labels(db, "t04-C3")
	if err != nil || len(labels) != 1 || labels[0].Labels["cta_delivery"] != "spoken-and-card" {
		t.Fatalf("Labels(t04-C3) = %+v %v", labels, err)
	}
}

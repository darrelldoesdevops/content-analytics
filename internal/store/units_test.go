package store

import (
	"regexp"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

var unitWords = regexp.MustCompile(`,\s*|\s+or\s+|[:.](\s+|$)`)

func TestContractUnits(t *testing.T) {
	t.Run("every unit the store holds is on the fixed list", func(t *testing.T) {
		db := storeWithEveryRecordTable(t)
		for _, q := range []string{
			`SELECT table_name || '.' || column_name, unit FROM contract_columns WHERE unit IS NOT NULL`,
			`SELECT 'metrics ' || name, unit FROM metrics`,
			`SELECT 'per_view_metrics ' || name, unit FROM per_view_metrics`,
			`SELECT 'benchmarks ' || name, unit FROM benchmarks`,
		} {
			rows, err := db.Query(q)
			if err != nil {
				t.Fatal(err)
			}
			n := 0
			for rows.Next() {
				var where, unit string
				if err := rows.Scan(&where, &unit); err != nil {
					t.Fatal(err)
				}
				n++
				if _, err := content.ParseUnit(unit); err != nil {
					t.Errorf("%s: %v", where, err)
				}
			}
			_ = rows.Close()
			if n == 0 {
				t.Errorf("%s found no units", q)
			}
		}
	})

	t.Run("the contract documents every unit", func(t *testing.T) {
		documented := map[string]bool{}
		for _, d := range contract {
			for _, c := range d.columns {
				documented[c.unit.String()] = true
				if c.name != "unit" {
					continue
				}
				for _, word := range unitWords.Split(c.meaning, -1) {
					documented[strings.TrimSuffix(strings.TrimSpace(word), " (0-100)")] = true
				}
			}
		}
		for _, u := range content.Units() {
			if !documented[u.String()] {
				t.Errorf("unit %q is neither a contract column's unit nor one a unit column's meaning lists", u)
			}
		}
	})
}

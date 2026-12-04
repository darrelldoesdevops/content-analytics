package store

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"flag"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
)

var update = flag.Bool("update", false, "rewrite testdata/contract.golden from the contract")

const contractGolden = "../../testdata/contract.golden"

const migrationPins = "migrations.sum"

var pinLine = regexp.MustCompile(`^([0-9a-f]{64})  migrations/(\S+)$`)

func readPins(text string) (map[string]string, error) {
	sums := map[string]string{}
	for i, line := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
		m := pinLine.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("line %d %q is not shasum -a 256 output for one file in migrations/", i+1, line)
		}
		if _, ok := sums[m[2]]; ok {
			return nil, fmt.Errorf("line %d pins %s again: a migration has one pin, and an applied migration never changes", i+1, m[2])
		}
		sums[m[2]] = m[1]
	}
	return sums, nil
}

func storeWithEveryRecordTable(t *testing.T) *sql.DB {
	t.Helper()
	data := dataWithSheet(t)
	if _, err := raw.Register(data, "../../testdata/t01/pieces.json", "../../testdata/labels.yaml", now); err != nil {
		t.Fatal(err)
	}
	if _, err := Rebuild(data); err != nil {
		t.Fatal(err)
	}
	db, err := OpenRecord(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	at := time.Date(2026, 1, 7, 17, 30, 0, 0, content.Pacific)
	run := runs.Record{Date: "2026-01-07", StartedAt: at, FinishedAt: at, Sources: []runs.Source{{Source: "fake", Status: runs.Read, LastReadOn: "2026-01-07"}}}
	if _, err := Write(db, Change{Run: &run}, at); err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO listed_posts (platform, listed_key, url, raw_path, recorded_at) VALUES ('youtube', 'k', 'https://example.com/youtube/k', 'sql', '2026-01-08T00:00:00Z')`,
		`INSERT INTO account_totals (platform, metric, value, from_day, through_day, read_at, source, raw_path) VALUES ('tiktok', 'followers', 10, '2026-01-06', '2026-01-06', '2026-01-07T00:00:00Z', 'api', 'sql')`,
		`INSERT INTO calls (made_on, batch, check_in, worked, recorded_at) VALUES ('2026-01-13', 't01', '7d', 'the hook', '2026-01-13T00:00:00Z')`,
		`INSERT INTO checkout_reads (span, endpoint, since_at, until_at, visitors, pageviews, read_at, raw_path, recorded_at) VALUES ('day', 'aggregate', '2026-11-23T08:00:00Z', '2026-11-24T07:59:59.999Z', 30, 41, '2026-11-24T17:00:00Z', 'sql', '2026-11-24T17:00:00Z')`,
		`INSERT INTO post_links (post_id, piece_id, platform, url, source, entered_at, raw_path, recorded_at) VALUES ('t01-A1-instagram', 't01-A1', 'instagram', 'https://example.com/instagram/a1', 'by_hand', '2026-01-08T00:00:00Z', 'sql', '2026-01-08T00:00:00Z')`,
		`INSERT INTO youtube_reach_reports (report_id, job_id, start_time, end_time, create_time, read_at, raw_path, recorded_at) VALUES ('r1', 'j1', '2026-01-05T08:00:00Z', '2026-01-06T08:00:00Z', '2026-01-06T20:00:00Z', '2026-01-07T00:00:00Z', 'sql', '2026-01-07T00:00:00Z')`,
		`INSERT INTO youtube_reach_rows (report_id, day, video_id, traffic_source_type, traffic_source_detail, operating_system, device_type, impressions, ctr) VALUES ('r1', '2026-01-05', 'v1', '3', '', '21', '2', 100, 0.05)`,
		`INSERT INTO retention_reads (link, check_in, elapsed_ratio, audience_watch_ratio, as_of, read_at, raw_path, recorded_at) VALUES ('https://example.com/youtube/k', '7d', 0.5, 0.7, '2026-01-08T08:00:00Z', '2026-01-11T17:00:00Z', 'sql', '2026-01-11T17:00:00Z')`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	return db
}

func insertOnlyTables(t *testing.T, db *sql.DB, atLeast int) []string {
	t.Helper()
	rows, err := db.Query(`SELECT tbl_name FROM sqlite_master WHERE type = 'trigger'
		AND name IN (tbl_name || '_no_update', tbl_name || '_no_delete', tbl_name || '_no_overwrite')
		GROUP BY tbl_name HAVING count(*) >= ? ORDER BY tbl_name`, atLeast)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		out = append(out, name)
	}
	return out
}

func sorted(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return out
}

func TestRecordTablesFollowTheContract(t *testing.T) {
	var said []string
	for _, d := range contract {
		if strings.HasPrefix(d.meaning, "The record") {
			said = append(said, d.name)
		}
	}
	said = sorted(said)
	db := storeWithEveryRecordTable(t)

	if got := sorted(recordTables); !slices.Equal(got, said) {
		t.Errorf("recordTables is %v; the contract says the record is %v", got, said)
	}
	guarded := insertOnlyTables(t, db, 1)
	if !slices.Equal(guarded, said) {
		t.Errorf("tables with any insert-only trigger are %v; the contract says the record is %v", guarded, said)
	}
	if full := insertOnlyTables(t, db, 3); !slices.Equal(full, said) {
		t.Errorf("tables with _no_update, _no_delete and _no_overwrite triggers are %v; the contract says the record is %v", full, said)
	}
	for _, table := range append(guarded, said...) {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n == 0 {
			t.Fatalf("%s has no rows to dump (%v)", table, err)
		}
	}
	b, err := Dump(db)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for name := range insertCounts(b) {
		got = append(got, name)
	}
	if want := sorted(append(slices.Clone(said), "schema_migrations")); !slices.Equal(sorted(got), want) {
		t.Errorf("store.sql holds rows of %v; want the record plus schema_migrations, %v", sorted(got), want)
	}
}

func contractRows(t *testing.T, db *sql.DB) []byte {
	t.Helper()
	var b bytes.Buffer
	b.WriteString("table_name\tcolumn_name\tunit\tmeaning\n")
	trows, err := db.Query(`SELECT table_name, meaning FROM contract_tables ORDER BY rowid`)
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ name, meaning string }
	var tabs []row
	for trows.Next() {
		var r row
		if err := trows.Scan(&r.name, &r.meaning); err != nil {
			t.Fatal(err)
		}
		tabs = append(tabs, r)
	}
	_ = trows.Close()
	for _, tab := range tabs {
		b.WriteString(tab.name + "\t\t\t" + tab.meaning + "\n")
		crows, err := db.Query(`SELECT column_name, COALESCE(unit, ''), meaning FROM contract_columns WHERE table_name = ? ORDER BY rowid`, tab.name)
		if err != nil {
			t.Fatal(err)
		}
		for crows.Next() {
			var col, unit, meaning string
			if err := crows.Scan(&col, &unit, &meaning); err != nil {
				t.Fatal(err)
			}
			b.WriteString(tab.name + "\t" + col + "\t" + unit + "\t" + meaning + "\n")
		}
		_ = crows.Close()
	}
	return b.Bytes()
}

func TestContractGolden(t *testing.T) {
	got := contractRows(t, memoryStore(t))
	if *update {
		if err := os.WriteFile(contractGolden, got, 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(contractGolden)
	if err != nil {
		t.Fatal(err)
	}
	gotLines, wantLines := strings.Split(string(got), "\n"), strings.Split(string(want), "\n")
	for _, w := range wantLines {
		if !slices.Contains(gotLines, w) {
			t.Errorf("contract row changed or gone: %q", w)
		}
	}
	for _, g := range gotLines {
		if !slices.Contains(wantLines, g) {
			t.Errorf("contract row not in %s: %q", contractGolden, g)
		}
	}
	if !t.Failed() && !bytes.Equal(got, want) {
		t.Error("contract rows moved")
	}
	if t.Failed() {
		t.Log("a changed or removed row needs Darrell; for an added row, run go test ./internal/store -run TestContractGolden -update")
	}
}

func TestMigrationsArePinned(t *testing.T) {
	text, err := os.ReadFile(migrationPins)
	if err != nil {
		t.Fatal(err)
	}
	migrationSums, err := readPins(string(text))
	if err != nil {
		t.Fatalf("%s: %v", migrationPins, err)
	}
	seen := map[string]bool{}
	for _, m := range migrations {
		seen[m.name] = true
		sum := sha256.Sum256([]byte(m.sql))
		got := hex.EncodeToString(sum[:])
		pinned, ok := migrationSums[m.name]
		switch {
		case !ok:
			t.Errorf("migration %s is not pinned: in internal/store run shasum -a 256 migrations/%s >> %s", m.name, m.name, migrationPins)
		case got != pinned:
			t.Errorf("migration %s changed (sha256 %s, pinned %s): stores that applied it keep the old one; add a new migration file instead", m.name, got, pinned)
		}
	}
	for name := range migrationSums {
		if !seen[name] {
			t.Errorf("migration %s is pinned but gone: an applied migration was removed", name)
		}
	}
}

func TestReadPinsRefusesASecondPin(t *testing.T) {
	a := strings.Repeat("a", 64)
	b := strings.Repeat("b", 64)
	for name, text := range map[string]string{
		"a second pin for one migration":   a + "  migrations/20261203T0905-made-up.sql\n" + b + "  migrations/20261203T0905-made-up.sql\n",
		"a line that is not shasum output": a + " 20261203T0905-made-up.sql\n",
		"an empty line":                    a + "  migrations/20261203T0905-made-up.sql\n\n",
	} {
		if _, err := readPins(text); err == nil {
			t.Errorf("%s: readPins took it", name)
		}
	}
	got, err := readPins(a + "  migrations/20261203T0905-made-up.sql\n")
	if err != nil || got["20261203T0905-made-up.sql"] != a {
		t.Errorf("readPins = %v, %v", got, err)
	}
}

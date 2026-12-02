package store

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"flag"
	"os"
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

var migrationSums = map[string]string{
	"20261201T2149-record.sql":          "4f9ed5c4bdeb7de6232a126880e0e7dc22b7da32d0a1195cb48e9cb1ca804db7",
	"20261201T2317-checkout-visits.sql": "330d30d9544b97b56c59211e57643a053f37566f1ba8ef2442c3a909b1416f05",
	"20261201T2357-post-types.sql":      "c459fe3206bc299b3660bb9379c311810a7144825fbf98cd7600b66ea6a2f638",
	"20261202T0148-baseline-types.sql":  "8e608419708b250e419214e33e274a0b892ee7b92a42d9b91810ac85d0e67d1a",
	"20261202T0153-post-links.sql":      "0dee8db2b9916a35356c25ca41e55643d1f9797850f8d8f97f251c6c397be19e",
	"20261202T0520-cta-delivery.sql":    "af402a525ef1d12ee641ca60b989cb6657180c14935fdea3fea4c8c78b65fd6c",
	"20261202T0740-youtube-reach.sql":   "ef7c539953dd6670dc24df6c44cbcdf63a2a0a7008965869e2a18763ea68d9ee",
	"20261202T0741-reach-by-source.sql": "3b69e4b6b1795447625f127fa9f6fa9a7ffb965c5197935273bd32fe05ca14db",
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
	seen := map[string]bool{}
	for _, m := range migrations {
		seen[m.name] = true
		sum := sha256.Sum256([]byte(m.sql))
		got := hex.EncodeToString(sum[:])
		pinned, ok := migrationSums[m.name]
		switch {
		case !ok:
			t.Errorf("migration %s is not pinned: add %q: %q to migrationSums", m.name, m.name, got)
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

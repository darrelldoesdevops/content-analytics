package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/datarepo"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

const fakeDir = "../../testdata/pass/fake"

func TestPass(t *testing.T) {
	imported := time.Date(2026, 1, 5, 9, 0, 0, 0, content.Pacific)
	day := time.Date(2026, 1, 13, 18, 0, 0, 0, content.Pacific)

	t.Run("reads the due Posts, rebuilds and commits without pushing", func(t *testing.T) {
		bare, data := dataClone(t)
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "pass", "--fake", fakeDir, "--no-push", "--data", data)
		for _, want := range []string{
			"fake: listed 6 Posts, 2 new (instagramigc1-instagram, youtubeytb1-youtube); 5 Check-ins due; 2 Raw reads",
			"recorded the run in run_records for 2026-01-13",
			"recomputed the store: 8 posts",
			`committed "pass 2026-01-13" in ` + data + ", not pushed",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("pass did not say %q:\n%s", want, out)
			}
		}
		if got := gitOut(t, data, "log", "--format=%s", "-1"); got != "pass 2026-01-13" {
			t.Fatalf("data log %q", got)
		}
		if got := gitOut(t, bare, "log", "--format=%s", "-1", "main"); got != "import-sheet t01" {
			t.Fatalf("--no-push pushed: remote head %q", got)
		}
		if got := gitOut(t, data, "status", "--porcelain", "--ignored"); got != "!! store.sqlite" {
			t.Fatalf("status after pass:\n%s", got)
		}
		files := gitOut(t, data, "show", "--name-only", "--format=", "HEAD")
		if !strings.Contains(files, "store.sql") || strings.Count(files, "raw/fake/2026-01-13/") != 2 {
			t.Fatalf("pass commit holds:\n%s", files)
		}

		db, err := store.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		var views float64
		var source string
		if err := db.QueryRow(`SELECT value, source FROM observations WHERE post_id = 't01-A2-tiktok' AND check_in = '7d' AND metric = 'views' AND status = 'read'`).Scan(&views, &source); err != nil || views != 5200 || source != "api" {
			t.Fatalf("t01-A2-tiktok 7d views %v from %s (%v)", views, source, err)
		}
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM numbers WHERE post_id = 'instagramigc1-instagram'`).Scan(&n); err != nil || n != 0 {
			t.Fatalf("instagramigc1-instagram was not due but has %d numbers (%v)", n, err)
		}
		if err := db.QueryRow(`SELECT value FROM observations WHERE post_id = 't01-A1-tiktok' AND check_in = '7d' AND metric = 'views'`).Scan(&views); err != nil || views != 9000 {
			t.Fatalf("the sheet's 7d views must stay, got %v (%v)", views, err)
		}
		if err := db.QueryRow(`SELECT value FROM observations WHERE post_id = 't01-A1-tiktok' AND check_in = '7d' AND metric = 'accounts_reached'`).Scan(&views); err != nil || views != 7100 {
			t.Fatalf("the collector fills what the sheet lacks, got %v (%v)", views, err)
		}
		var batch any
		if err := db.QueryRow(`SELECT batch FROM pieces WHERE id = 'youtubeytb1'`).Scan(&batch); err != nil || batch != nil {
			t.Fatalf("the new Piece's batch is %v (%v), want NULL", batch, err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM account_totals`).Scan(&n); err != nil || n != 2 {
			t.Fatalf("%d account totals (%v)", n, err)
		}
		if err := db.QueryRow(`SELECT count(*) FROM daily_pass_sources WHERE pass_date = '2026-01-13' AND source = 'fake' AND status = 'read' AND days_unread = 0`).Scan(&n); err != nil || n != 1 {
			t.Fatalf("daily_pass_sources has %d read rows for fake (%v)", n, err)
		}

		out = mustCa(t, day.Add(4*time.Hour), "pass", "--fake", fakeDir, "--data", data)
		if !strings.Contains(out, "the Daily pass already ran on 2026-01-13") || strings.Contains(out, "recomputed") {
			t.Fatalf("second pass said:\n%s", out)
		}
		if got := gitOut(t, data, "log", "--format=%s", "-1"); got != "pass 2026-01-13" {
			t.Fatalf("second pass committed %q", got)
		}
	})

	t.Run("pushes by default", func(t *testing.T) {
		bare, data := dataClone(t)
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "pass", "--fake", fakeDir, "--data", data)
		if !strings.Contains(out, `committed and pushed "pass 2026-01-13"`) {
			t.Fatalf("pass said:\n%s", out)
		}
		if got := gitOut(t, bare, "log", "--format=%s", "-1", "main"); got != "pass 2026-01-13" {
			t.Fatalf("remote head %q", got)
		}
	})

	t.Run("a pass records and commits Raw reads a killed run left behind", func(t *testing.T) {
		_, data := dataClone(t)
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--no-push", "--data", data)
		var nums content.Numbers
		nums.Set("views", 1250)
		left, err := raw.WriteManual(data, raw.Entry{Piece: "t01-A2", Platform: content.TikTok, ReadAt: day.Add(-time.Hour), Source: content.Manual, Numbers: nums}, day.Add(-time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		out := mustCa(t, day, "pass", "--fake", fakeDir, "--no-push", "--data", data)
		if !strings.Contains(out, "recorded "+left+", which an earlier ca archived but did not record") || !strings.Contains(out, `committed "keep the store and archived responses an earlier ca left uncommitted"`) {
			t.Fatalf("pass said:\n%s", out)
		}
		if got := gitOut(t, data, "log", "--format=%s", "-1", "--", left); got != "keep the store and archived responses an earlier ca left uncommitted" {
			t.Fatalf("the left-over read is in commit %q", got)
		}
		if got := gitOut(t, data, "status", "--porcelain", "--ignored"); got != "!! store.sqlite" {
			t.Fatalf("status after pass:\n%s", got)
		}
	})

	t.Run("a crash's half-written or broken files are moved aside, never committed", func(t *testing.T) {
		_, data := dataClone(t)
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--no-push", "--data", data)
		var nums content.Numbers
		nums.Set("views", 1250)
		good, err := raw.WriteManual(data, raw.Entry{Piece: "t01-A2", Platform: content.TikTok, ReadAt: day.Add(-time.Hour), Source: content.Manual, Numbers: nums}, day.Add(-time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Join(data, "raw", "manual", "2026-01-13")
		for name, body := range map[string]string{
			"20260114T010000.000Z-t01-A1-tiktok.json": `{"piece": "t01-A1", "platf`,
			".20260114T020000.000Z-x.json.tmp-12345":  `{"pie`,
		} {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}

		out := mustCa(t, day, "pass", "--fake", fakeDir, "--no-push", "--data", data)
		for _, want := range []string{
			"moved it to _damaged/raw/manual/2026-01-13/20260114T010000.000Z-t01-A1-tiktok.json, not committed",
			`committed "keep the store and archived responses an earlier ca left uncommitted"`,
			"recomputed the store: 8 posts",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("pass did not say %q:\n%s", want, out)
			}
		}
		if got := gitOut(t, data, "log", "--format=%s", "-1", "--", good); got != "keep the store and archived responses an earlier ca left uncommitted" {
			t.Fatalf("the good left-over read is in commit %q", got)
		}
		if got := gitOut(t, data, "ls-files", "_damaged", "raw/manual"); got != good {
			t.Fatalf("tracked in raw/manual and _damaged:\n%s", got)
		}
		if _, err := os.Stat(filepath.Join(dir, ".20260114T020000.000Z-x.json.tmp-12345")); !os.IsNotExist(err) {
			t.Fatalf("the temp file was not removed: %v", err)
		}
		mustCa(t, day, "rebuild", "--force", "--no-push", "--data", data)
	})

	t.Run("a pass pushes commits an earlier pass could not", func(t *testing.T) {
		bare, data := dataClone(t)
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--no-push", "--data", data)
		mustCa(t, day, "pass", "--fake", fakeDir, "--no-push", "--data", data)
		out := mustCa(t, day.Add(time.Hour), "pass", "--fake", fakeDir, "--data", data)
		if !strings.Contains(out, "pushed 2 earlier commit(s)") {
			t.Fatalf("pass said:\n%s", out)
		}
		if got := gitOut(t, bare, "log", "--format=%s", "-1", "main"); got != "pass 2026-01-13" {
			t.Fatalf("remote head %q", got)
		}
	})

	t.Run("a second ca is refused while another holds the lock", func(t *testing.T) {
		_, data := dataClone(t)
		unlock, err := datarepo.Lock(data, "ca pass")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ca(t, day, "pass", "--fake", fakeDir, "--data", data); err == nil || !strings.Contains(err.Error(), "ca pass (pid ") {
			t.Fatalf("want a lock error, got %v", err)
		}
		if _, err := ca(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data); err == nil || !strings.Contains(err.Error(), "ca pass (pid ") {
			t.Fatalf("want a lock error from import-sheet, got %v", err)
		}
		unlock()
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--no-push", "--data", data)
		if _, err := ca(t, day, "read", "t01-A1", "tiktok", "--views", "5", "--at", "2026-01-13 17:00", "--no-push", "--data", data); err != nil {
			t.Fatalf("read after unlock: %v", err)
		}
		if got := gitOut(t, data, "status", "--porcelain", "--ignored"); got != "!! store.sqlite" {
			t.Fatalf("the lock file shows in the data repo:\n%s", got)
		}
	})

	t.Run("CA_NOW is refused for a data repo that pushes to the network", func(t *testing.T) {
		_, data := dataClone(t)
		fixedClock = true
		t.Cleanup(func() { fixedClock = false })
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--no-push", "--data", data)
		gitOut(t, data, "remote", "set-url", "origin", "https://example.com/content-analytics-data.git")
		if _, err := ca(t, day, "pass", "--fake", fakeDir, "--no-push", "--data", data); err == nil || !strings.Contains(err.Error(), "CA_NOW") {
			t.Fatalf("want a CA_NOW error, got %v", err)
		}
	})

	t.Run("a short pass prints only what it did", func(t *testing.T) {
		fixture := t.TempDir()
		if err := os.WriteFile(filepath.Join(fixture, "platform.json"), []byte(`{"posts":[
			{"platform":"youtube","id":"w1","url":"https://example.com/youtube/w1","published_at":"2026-01-05T08:00:00-08:00"},
			{"platform":"youtube","id":"s2","url":"https://example.com/youtube/s2","published_at":"2026-01-11T10:00:00-08:00"}],
			"numbers":{"https://example.com/youtube/w1":{"views":2100},"https://example.com/youtube/s2":{"views":510}},"account_totals":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		data := t.TempDir()
		mon9 := time.Date(2026, 1, 12, 9, 0, 0, 0, content.Pacific)
		out := mustCa(t, mon9, "pass", "--fake", fixture, "--data", data)
		if !strings.Contains(out, "fake: listed 2 Posts, 2 new (youtubes2-youtube, youtubew1-youtube); 1 Check-ins due; 2 Raw reads") {
			t.Fatalf("full pass said:\n%s", out)
		}
		out = mustCa(t, mon9.Add(3*time.Hour), "pass", "--fake", fixture, "--data", data)
		if !strings.Contains(out, "this short pass did:\nfake (late reads): listed 0 Posts; 1 Check-ins due; 1 Raw reads\n") {
			t.Fatalf("short pass said:\n%s", out)
		}
	})

	t.Run("a skipped source says why", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, imported, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "pass", "--fake", "../../testdata/pass/fake-expired", "--data", data)
		if !strings.Contains(out, "fake: skipped: expired login; never read") {
			t.Fatalf("pass said:\n%s", out)
		}
	})

	t.Run("with no collectors it still records the pass", func(t *testing.T) {
		data := t.TempDir()
		out := mustCa(t, day, "pass", "--data", data)
		if !strings.Contains(out, "no collectors yet") || !strings.Contains(out, "recorded the run in run_records for 2026-01-13") {
			t.Fatalf("pass said:\n%s", out)
		}
		if _, err := os.Stat(filepath.Join(data, "store.sqlite")); err != nil {
			t.Fatal(err)
		}
	})
}

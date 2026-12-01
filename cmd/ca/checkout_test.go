package main

import (
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/fake"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
	"github.com/darrelldoesdevops/content-analytics/internal/verify"
)

func init() { checkoutFlag = verify.CheckoutFlag }

const checkoutFake = "../../testdata/checkout/"

func sinceRow(t *testing.T, data string) string {
	t.Helper()
	db, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var basis, missing, through string
	var visitors, pageviews float64
	if err := db.QueryRow(`SELECT basis, days_missing, through_day, visitors, pageviews FROM checkout_visits WHERE span = 'since'`).Scan(&basis, &missing, &through, &visitors, &pageviews); err != nil {
		t.Fatal(err)
	}
	return strings.Join([]string{basis, missing, through, ftoa(visitors), ftoa(pageviews)}, "|")
}

func ftoa(f float64) string { return strconv.FormatFloat(f, 'g', -1, 64) }

func TestCheckoutPass(t *testing.T) {
	nov27 := time.Date(2026, 11, 27, 9, 0, 0, 0, content.Pacific)

	t.Run("reads each day once and the range every pass, and rebuilds the same", func(t *testing.T) {
		data := t.TempDir()
		out := mustCa(t, nov27, "pass", "--checkout-fake", checkoutFake+"vercel", "--data", data)
		if !strings.Contains(out, "checkout: listed 0 Posts; 0 Check-ins due; 5 Raw reads; 1 archived responses") {
			t.Fatalf("first pass said:\n%s", out)
		}
		out = mustCa(t, nov27.AddDate(0, 0, 1), "pass", "--checkout-fake", checkoutFake+"vercel", "--data", data)
		if !strings.Contains(out, "checkout: listed 0 Posts; 0 Check-ins due; 2 Raw reads; 1 archived responses") {
			t.Fatalf("second pass said:\n%s", out)
		}
		if got := sinceRow(t, data); got != `vercel_count|[]|2026-11-28|92|114` {
			t.Fatalf("since November 23: %s", got)
		}
		archived, err := filepath.Glob(filepath.Join(data, "raw", "checkout", "2026-11-28", "*-visits.json"))
		if err != nil || len(archived) != 1 {
			t.Fatalf("archived %v (%v)", archived, err)
		}
		b, err := os.ReadFile(archived[0])
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), fake.CLIToken) || strings.Count(string(b), `"span":"day"`) != 1 {
			t.Fatalf("the second pass archived:\n%s", b)
		}

		mustCa(t, nov27.AddDate(0, 0, 1), "rebuild", "--force", "--data", data)
		if got := sinceRow(t, data); got != `vercel_count|[]|2026-11-28|92|114` {
			t.Fatalf("since November 23 after a rebuild: %s", got)
		}
	})

	t.Run("a refused login skips checkout with its reason and never shows the CLI's stderr", func(t *testing.T) {
		data := t.TempDir()
		out := mustCa(t, nov27, "pass", "--checkout-fake", checkoutFake+"expired", "--data", data)
		if !strings.Contains(out, "checkout: skipped: Vercel refused the Vercel CLI's login (403); run `vercel login` as an account that can read the checkout project; never read") || strings.Contains(out, fake.CLIToken) {
			t.Fatalf("pass said:\n%s", out)
		}
		db, err := store.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		var reason string
		if err := db.QueryRow(`SELECT reason FROM run_records WHERE source = 'checkout'`).Scan(&reason); err != nil || !strings.HasPrefix(reason, "Vercel refused the Vercel CLI's login") {
			t.Fatalf("run record reason %q (%v)", reason, err)
		}
		if _, err := os.Stat(filepath.Join(data, "raw", "checkout")); !os.IsNotExist(err) {
			t.Fatalf("a refused pass archived something: %v", err)
		}
	})

	t.Run("a missing project skips checkout", func(t *testing.T) {
		data := t.TempDir()
		out := mustCa(t, nov27, "pass", "--checkout-fake", checkoutFake+"no-project", "--data", data)
		if !strings.Contains(out, "checkout: skipped: no VERCEL_PROJECT_ID in .env; never read") {
			t.Fatalf("pass said:\n%s", out)
		}
	})

	t.Run("the ca Darrell runs skips checkout with no .env and says why", func(t *testing.T) {
		fs := flag.NewFlagSet("pass", flag.ContinueOnError)
		fs.String("data", t.TempDir(), "")
		t.Chdir(t.TempDir())
		cs, err := vercelCheckout(fs)()
		if err != nil || len(cs) != 1 || cs[0].Source() != "checkout" {
			t.Fatalf("collectors %v, %v", cs, err)
		}
		_, err = cs[0].List(nov27)
		var skip *pass.SkipError
		if !errors.As(err, &skip) || !strings.Contains(skip.Reason, "no .env file") {
			t.Fatalf("want a skip naming the missing .env, got %v", err)
		}
	})

	t.Run("an old day is read from visits/count, and one Vercel refuses keeps the reason", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, nov27, "pass", "--checkout-fake", checkoutFake+"vercel", "--data", data)
		out := mustCa(t, nov27.AddDate(0, 1, 0), "pass", "--checkout-fake", checkoutFake+"vercel", "--data", data)
		if !strings.Contains(out, "checkout: listed 0 Posts; 0 Check-ins due; 31 Raw reads") {
			t.Fatalf("pass said:\n%s", out)
		}
		if got := sinceRow(t, data); got != `vercel_count|[]|2026-12-27|104|128` {
			t.Fatalf("since November 23: %s", got)
		}
		db, err := store.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		var old, refused string
		if err := db.QueryRow(`SELECT v.status || '|' || quote(v.visitors) || '|' || r.endpoint FROM checkout_visits v JOIN checkout_reads r ON r.raw_path = v.raw_path AND r.span = 'day' AND r.since_at = '2026-11-27T08:00:00Z' WHERE v.from_day = '2026-11-27'`).Scan(&old); err != nil || old != "read|12|count" {
			t.Fatalf("November 27: %q (%v)", old, err)
		}
		if err := db.QueryRow(`SELECT status || '|' || reason FROM checkout_visits WHERE span = 'day' AND from_day = '2026-11-28'`).Scan(&refused); err != nil || refused != "not_read|Vercel answered 402 Upgrade to query this range" {
			t.Fatalf("November 28: %q (%v)", refused, err)
		}
	})

	t.Run("a busy Vercel skips checkout with its reason", func(t *testing.T) {
		out := mustCa(t, nov27, "pass", "--checkout-fake", checkoutFake+"busy", "--data", t.TempDir())
		if !strings.Contains(out, "checkout: skipped: Vercel answered 503 Response Error for 2026-11-23 visits; the next slot retries; never read") {
			t.Fatalf("pass said:\n%s", out)
		}
	})
}

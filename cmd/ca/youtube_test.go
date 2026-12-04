package main

import (
	"bytes"
	"database/sql"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/fakeyoutube"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
	"github.com/darrelldoesdevops/content-analytics/internal/youtube"
)

const youtubeDir = "../../testdata/pass/youtube"

var firstYouTubePass = time.Date(2026, 1, 13, 18, 0, 0, 0, content.Pacific)

func TestYouTube(t *testing.T) {
	if testing.Short() {
		t.Skip("builds ca twice")
	}

	t.Run("the ca Darrell runs has no made-up Google and refuses --youtube", func(t *testing.T) {
		bin := buildCa(t)
		b, err := os.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"internal/fakeyoutube", fakeyoutube.ClientSecret, fakeyoutube.RefreshToken} {
			if bytes.Contains(b, []byte(s)) {
				t.Errorf("the default build contains %q", s)
			}
		}
		if out, err := caBinary(t, bin, "", "pass", "--youtube", youtubeDir, "--data", t.TempDir()); err == nil || !strings.Contains(out, "flag provided but not defined: -youtube") {
			t.Fatalf("--youtube was accepted: %v\n%s", err, out)
		}
	})

	t.Run("the YouTube collector joins the pass only beside a client secret", func(t *testing.T) {
		root := t.TempDir()
		data := filepath.Join(root, "data")
		out := mustCa(t, firstYouTubePass, "pass", "--data", data)
		if strings.Contains(out, "youtube") {
			t.Fatalf("a pass with no client_secret*.json ran YouTube:\n%s", out)
		}
		if err := os.WriteFile(filepath.Join(root, "client_secret.json"), []byte(`{"installed":{"client_id":"x","client_secret":"y"}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		out = mustCa(t, firstYouTubePass.AddDate(0, 0, 1), "pass", "--data", data)
		if !strings.Contains(out, "youtube: skipped: log in to YouTube again: .yt-token.json is missing") {
			t.Fatalf("a pass beside a client secret and no token:\n%s", out)
		}
	})

	t.Run("ca pass --youtube reads, fills in later and skips a revoked token", func(t *testing.T) {
		bin := buildCa(t, "verify")
		data := t.TempDir()
		pass := func(caNow, dir string) string {
			t.Helper()
			out, err := caBinary(t, bin, caNow, "pass", "--youtube", dir, "--no-push", "--data", data)
			if err != nil {
				t.Fatalf("pass at %s: %v\n%s", caNow, err, out)
			}
			for _, secret := range []string{"made-up-access", "made-up-stale-access", fakeyoutube.RefreshToken, fakeyoutube.ClientSecret, "Bearer", "Authorization"} {
				if strings.Contains(out, secret) {
					t.Errorf("pass at %s printed %q:\n%s", caNow, secret, out)
				}
			}
			return out
		}
		out := pass("2026-01-13 18:00", youtubeDir)
		if want := "youtube: listed 4 Posts, 4 new (youtubeLive0000003-youtube, youtubeLong0000002-youtube, youtubeShrt0000001-youtube, youtubeShrt0000004-youtube); 3 Check-ins due; 5 Raw reads; 2 archived responses"; !strings.Contains(out, want) {
			t.Fatalf("first pass did not say %q:\n%s", want, out)
		}
		out = pass("2026-01-20 09:00", youtubeDir)
		if want := "youtube: listed 4 Posts; 1 Check-ins due; 8 Raw reads; 2 archived responses"; !strings.Contains(out, want) {
			t.Fatalf("second pass did not say %q:\n%s", want, out)
		}
		out = pass("2026-01-21 09:00", "../../testdata/pass/youtube-revoked")
		if want := "youtube: skipped: log in to YouTube again; last read 2026-01-20, 1 day(s) unread"; !strings.Contains(out, want) {
			t.Fatalf("revoked pass did not say %q:\n%s", want, out)
		}

		db, err := store.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		var engaged sql.NullFloat64
		var status string
		if err := db.QueryRow(`SELECT status, value FROM observations WHERE post_id = 'youtubeShrt0000004-youtube' AND check_in = '7d' AND metric = 'engaged_views'`).Scan(&status, &engaged); err != nil || status != "not_yet_read" || engaged.Valid {
			t.Fatalf("Shrt0000004 7d engaged_views %s %v (%v), want not_yet_read and NULL: its last day is past the account report", status, engaged, err)
		}
		if err := db.QueryRow(`SELECT status, value FROM observations WHERE post_id = 'youtubeLong0000002-youtube' AND check_in = '7d' AND metric = 'engaged_views'`).Scan(&status, &engaged); err != nil || status != "read" || engaged.Float64 != 592 {
			t.Fatalf("Long0000002 7d engaged_views %s %v (%v), want 592 with its missing 2026-01-09 as 0", status, engaged, err)
		}
		var reason string
		if err := db.QueryRow(`SELECT reason FROM run_records WHERE pass_date = '2026-01-21' AND source = 'youtube'`).Scan(&reason); err != nil || reason != "log in to YouTube again" {
			t.Fatalf("run record reason %q (%v)", reason, err)
		}
	})

	t.Run("ca pass --youtube keeps each reach file once", func(t *testing.T) {
		bin := buildCa(t, "verify")
		data := t.TempDir()
		for _, c := range []struct {
			caNow string
			kept  int
		}{{"2026-01-14 09:00", 8}, {"2026-01-17 09:00", 11}} {
			if out, err := caBinary(t, bin, c.caNow, "pass", "--youtube", "../../testdata/pass/youtube-reach", "--no-push", "--data", data); err != nil || strings.Contains(out, "Reporting API") {
				t.Fatalf("pass at %s: %v\n%s", c.caNow, err, out)
			}
			db, err := store.Open(data)
			if err != nil {
				t.Fatal(err)
			}
			kept, err := store.KeptReach(db)
			_ = db.Close()
			if err != nil || len(kept) != c.kept {
				t.Fatalf("after the pass at %s the store keeps %d reach files (%v), want %d", c.caNow, len(kept), err, c.kept)
			}
		}
	})
}

func TestYouTubeBesideDataKeepsReach(t *testing.T) {
	root := t.TempDir()
	if err := fakeyoutube.WriteCredentials(root); err != nil {
		t.Fatal(err)
	}
	fs := flag.NewFlagSet("pass", flag.ContinueOnError)
	fs.String("data", filepath.Join(t.TempDir(), "data"), "")
	fs.String("credentials", root, "")
	collectors, err := youtubeBesideData(fs)()
	if err != nil || len(collectors) != 1 {
		t.Fatalf("%v %v", collectors, err)
	}
	c, ok := collectors[0].(*youtube.Collector)
	if !ok || c.ReportingURL != youtube.ReportingAPI || c.KeptReach == nil {
		t.Fatalf("the pass's YouTube collector does not keep reach files from %s: %+v", youtube.ReportingAPI, collectors[0])
	}
}

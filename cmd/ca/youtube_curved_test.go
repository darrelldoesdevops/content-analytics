package main

import (
	"flag"
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/fakeyoutube"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
	"github.com/darrelldoesdevops/content-analytics/internal/verify"
	"github.com/darrelldoesdevops/content-analytics/internal/youtube"
)

func TestYouTubeCollectorKnowsWhatItHas(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	for name, flags := range map[string]func(*flag.FlagSet) func() ([]pass.Collector, error){"ca": youtubeBesideData, "the verification build": verify.YouTubeFlag(parseTime)} {
		root := t.TempDir()
		if err := fakeyoutube.WriteCredentials(root); err != nil {
			t.Fatal(err)
		}
		data := filepath.Join(root, "data")
		fs := flag.NewFlagSet("pass", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.String("data", data, "")
		fs.String("credentials", "", "")
		made := flags(fs)
		_ = fs.Parse([]string{"--youtube=" + youtubeDir})
		cs, err := made()
		if err != nil || len(cs) != 1 {
			t.Fatalf("%s: collectors %v (%v)", name, cs, err)
		}
		c, ok := cs[0].(*youtube.Collector)
		if !ok || c.Typed == nil || c.Curved == nil {
			t.Fatalf("%s's YouTube collector would ask again for the types or retention curves it already has", name)
		}

		at := time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)
		server := fakeyoutube.Start(youtubeDir, func() time.Time { return at })
		t.Cleanup(server.Close)
		c.TokenURL, c.DataURL, c.AnalyticsURL, c.ReportingURL, c.Log = server.TokenURL(), server.DataURL(), server.AnalyticsURL(), server.ReportingURL(), io.Discard
		db, err := store.OpenRecord(data)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		for range 3 {
			if _, err := pass.Run(db, data, cs, func() time.Time { return at }); err != nil {
				t.Fatal(err)
			}
			at = at.Add(24 * time.Hour)
		}
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM retention_reads`).Scan(&n); err != nil || n != 10 {
			t.Errorf("%s: %d retention reads after three passes (%v), want Shrt0000001's one 7d curve of 10 points, asked once", name, n, err)
		}
	}
}

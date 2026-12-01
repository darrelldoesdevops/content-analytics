package tiktok_test

import (
	"archive/zip"
	"bytes"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/tiktok"
)

func TestExportWeekly(t *testing.T) {
	data := t.TempDir()
	s := startStudio(t, studioDir)
	export := func(now time.Time) []string {
		res := runPass(t, data, []pass.Collector{tiktok.NewExport(s.Browser, s.URL, data)}, now)
		src := res.Record.Sources[0]
		if src.Status != "read" {
			t.Fatalf("%s: export %s %q", now, src.Status, src.Reason)
		}
		return src.Archived
	}

	if got := export(passTime); len(got) != 1 || got[0] != "raw/tiktokexport/2026-01-13/180000-studio.zip" {
		t.Fatalf("first pass archived %v, want the ZIP", got)
	}
	for _, d := range []int{1, 6} {
		if got := export(passTime.AddDate(0, 0, d)); len(got) != 0 {
			t.Fatalf("day +%d archived %v; the ZIP is fetched at most once per 7 days", d, got)
		}
	}
	if got := export(passTime.AddDate(0, 0, 7)); len(got) != 1 || !strings.HasPrefix(got[0], "raw/tiktokexport/2026-01-20/") {
		t.Fatalf("day +7 archived %v, want a new ZIP", got)
	}
}

func TestExportByHand(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"list.json", "list-2.json", "list-3.json", "list-requests.json", "studio.zip", "insight/7450000000000000001.json"} {
		copyFile(t, filepath.Join(studioDir, name), filepath.Join(dir, name))
	}
	if err := os.WriteFile(filepath.Join(dir, "studio.json"), []byte(`{"session_cookie_expires": "2026-07-01T00:00:00Z", "download": "broken", "handle": "made.up.creator"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	s := startStudio(t, dir)
	data := t.TempDir()

	t.Run("a broken download says so in the run record and the Posts are still read", func(t *testing.T) {
		res := runPass(t, data, collectors(s, data), passTime)
		posts, exp := res.Record.Sources[0], res.Record.Sources[1]
		if posts.Status != "read" || posts.Listed != 8 || posts.Reads != 2 {
			t.Fatalf("tiktok %+v; want post 1 read (insight and hourly views) and the Posts Studio has no page for passed over", posts)
		}
		want := "the Studio ZIP download broke (the download is not a ZIP: zip: not a valid zip file); drop a ZIP downloaded by hand into data/raw/tiktokexport/2026-01-13/"
		if exp.Status != "skipped" || exp.Reason != want {
			t.Fatalf("tiktokexport %s %q\nwant skipped %q", exp.Status, exp.Reason, want)
		}
	})

	t.Run("a ZIP dropped by hand counts as this week's", func(t *testing.T) {
		copyFile(t, filepath.Join(studioDir, "studio.zip"), filepath.Join(data, "raw", "tiktokexport", "2026-01-14", "studio.zip"))
		last, err := tiktok.LastExport(data)
		if err != nil || !last.Equal(time.Date(2026, 1, 14, 0, 0, 0, 0, passTime.Location())) {
			t.Fatalf("LastExport = %v, %v", last, err)
		}
		c, err := raw.ArchivedParts(data, "raw/tiktokexport/2026-01-14/studio.zip")
		if err != nil || len(c.Totals) == 0 {
			t.Fatalf("the dropped ZIP does not parse: %v", err)
		}
		r, err := tiktok.NewExport(s.Browser, s.URL, data).List(passTime.AddDate(0, 0, 3))
		if err != nil || len(r.Body) != 0 {
			t.Fatalf("a pass 2 days after the dropped ZIP downloaded again: %v", err)
		}
	})
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()
	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(to, b, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestParseExport(t *testing.T) {
	const kept = "raw/tiktokexport/2026-01-13/180000-studio.zip"
	totals := func(t *testing.T, files map[string]string) map[string]string {
		t.Helper()
		c, err := raw.Parse(tiktok.ExportSource, zipOf(t, files), kept)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, a := range c.Totals {
			if !a.From.Equal(a.Through) || a.Source != "studio_export" {
				t.Fatalf("total %+v", a)
			}
			out[a.Metric+" "+a.From.Format(time.DateOnly)] = strconv.FormatFloat(a.Value, 'f', -1, 64)
		}
		return out
	}

	t.Run("a day label without a year is the latest such day not after the ZIP", func(t *testing.T) {
		got := totals(t, map[string]string{"Overview.csv": "\ufeff\"Date\",\"Video Views\"\r\n\"February 29\",\"5\"\r\n\"December 31\",\"10\"\r\n\"January 13\",\"20\"\r\n"})
		if got["views 2025-12-31"] != "10" || got["views 2026-01-13"] != "20" || got["views 2024-02-29"] != "5" || len(got) != 3 {
			t.Fatalf("totals %v", got)
		}
	})

	t.Run("a day listed twice with different numbers is left out", func(t *testing.T) {
		got := totals(t, map[string]string{"Overview.csv": "Date,Video Views,Likes\nJanuary 9,10,1\nJanuary 9,12,1\nJanuary 10,5,\n"})
		if _, ok := got["views 2026-01-09"]; ok || got["likes 2026-01-09"] != "1" || got["views 2026-01-10"] != "5" {
			t.Fatalf("totals %v", got)
		}
		if _, ok := got["likes 2026-01-10"]; ok {
			t.Fatal("an empty cell became a number")
		}
	})

	t.Run("a LIVE row is the UTC day it labels in Pacific time, and a day of zeros had no LIVE", func(t *testing.T) {
		live, err := os.ReadFile("../../testdata/tiktok/export/LIVE.csv")
		if err != nil {
			t.Fatal(err)
		}
		got := totals(t, map[string]string{"LIVE.csv": string(live)})
		want := map[string]string{
			"live_views 2026-01-10": "640", "live_unique_viewers 2026-01-10": "210", "live_peak_concurrent_viewers 2026-01-10": "38",
			"live_average_concurrent_viewers 2026-01-10": "14", "live_new_followers 2026-01-10": "9", "live_average_watch_duration 2026-01-10": "72",
			"live_live_duration 2026-01-10": "3900", "live_total_live_streams 2026-01-10": "1",
		}
		if len(got) != len(want) {
			t.Fatalf("totals %v", got)
		}
		for k, v := range want {
			if got[k] != v {
				t.Errorf("%s = %s, want %s", k, got[k], v)
			}
		}
	})

	t.Run("a CSV or a whole ZIP that unpacks past its cap is refused", func(t *testing.T) {
		big := "Date,Video Views\n" + strings.Repeat("x", tiktok.MaxCSVBytes)
		if _, err := raw.Parse(tiktok.ExportSource, zipOf(t, map[string]string{"Overview.csv": big}), kept); err == nil || !strings.Contains(err.Error(), "cap for one CSV") {
			t.Fatalf("one oversized CSV: %v", err)
		}
		files := map[string]string{}
		for i := range tiktok.MaxZipBytes/tiktok.MaxCSVBytes + 1 {
			files["Other"+strconv.Itoa(i)+".csv"] = "Date\n" + strings.Repeat("x", tiktok.MaxCSVBytes-16)
		}
		if _, err := raw.Parse(tiktok.ExportSource, zipOf(t, files), kept); err == nil || !strings.Contains(err.Error(), "unpack to more than") {
			t.Fatalf("an oversized ZIP: %v", err)
		}
	})

	t.Run("a ZIP with none of the known CSVs is refused", func(t *testing.T) {
		if _, err := raw.Parse(tiktok.ExportSource, zipOf(t, map[string]string{"Gender.csv": "Date,Female\nJanuary 9,1\n"}), kept); err == nil {
			t.Fatal("accepted")
		}
	})
}

func TestStudioZipMatchesItsCSVs(t *testing.T) {
	zr, err := zip.OpenReader(filepath.Join(studioDir, "studio.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = zr.Close() }()
	var names []string
	for _, f := range zr.File {
		names = append(names, f.Name)
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		got, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join("../../testdata/tiktok/export", f.Name))
		if err != nil || !bytes.Equal(got, want) {
			t.Errorf("studio.zip %s differs from testdata/tiktok/export/%s (%v)", f.Name, f.Name, err)
		}
	}
	csvs, _ := filepath.Glob("../../testdata/tiktok/export/*.csv")
	if len(csvs) != len(names) {
		t.Fatalf("studio.zip holds %v; testdata/tiktok/export has %v", names, csvs)
	}
	slices.Sort(names)
	if !slices.Contains(names, "LIVE.csv") {
		t.Fatalf("names %v", names)
	}
}

func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for name, body := range files {
		f, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(f, body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

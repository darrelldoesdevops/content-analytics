package raw

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

type testListing struct {
	At    time.Time `json:"at"`
	Posts []struct {
		Platform  string     `json:"platform"`
		Key       string     `json:"key"`
		URL       string     `json:"url"`
		Published *time.Time `json:"published"`
	} `json:"posts"`
	Reads []struct {
		URL   string   `json:"url"`
		Views *float64 `json:"views"`
	} `json:"reads"`
	Followers *float64 `json:"followers"`
}

func parseTestListing(b []byte, path string) (Collected, error) {
	var l testListing
	if err := json.Unmarshal(b, &l); err != nil {
		return Collected{}, err
	}
	var c Collected
	for _, p := range l.Posts {
		c.Listed = append(c.Listed, Listed{Platform: content.Platform(p.Platform), Key: p.Key, URL: p.URL, PublishedAt: p.Published})
	}
	for _, r := range l.Reads {
		var n content.Numbers
		if r.Views != nil {
			n.Set("views", *r.Views)
		}
		c.Reads = append(c.Reads, Read{Path: path, URL: r.URL, ReadAt: l.At, AsOf: l.At, Kind: content.Poll, Source: content.API, Numbers: n})
	}
	if l.Followers != nil {
		day := time.Date(2026, 1, 12, 0, 0, 0, 0, content.Pacific)
		c.Totals = append(c.Totals, AccountTotal{Platform: content.TikTok, Metric: "followers", Value: *l.Followers, From: day, Through: day, ReadAt: l.At, Source: content.API, Path: path})
	}
	return c, nil
}

func init() { RegisterParser("rawtest", parseTestListing) }

func writeRaw(t *testing.T, data, rel, body string) {
	t.Helper()
	path := filepath.Join(data, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func postByID(set Set, id content.PostID) (content.Post, bool) {
	for _, p := range set.Posts {
		if p.ID == id {
			return p, true
		}
	}
	return content.Post{}, false
}

func TestCollected(t *testing.T) {
	now := time.Date(2026, 1, 13, 9, 0, 0, 0, content.Pacific)
	sheet := func(t *testing.T) string {
		t.Helper()
		data := t.TempDir()
		if _, _, err := ImportSheet(data, "../../testdata/t01-sheet.csv", "t01", now); err != nil {
			t.Fatal(err)
		}
		return data
	}

	t.Run("a listed Post with a known link is that Post", func(t *testing.T) {
		data := sheet(t)
		writeRaw(t, data, "raw/rawtest/2026-01-13/090000-list.json", `{"at":"2026-01-13T09:00:00-08:00","posts":[
			{"platform":"tiktok","key":"7001","url":"https://www.example.com/tiktok/a1/?lang=en","published":"2026-01-05T17:02:00-08:00"}]}`)
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(set.Posts) != 6 {
			t.Fatalf("got %d posts, want the sheet's 6", len(set.Posts))
		}
		p, _ := postByID(set, "t01-A1-tiktok")
		if p.Published == nil || !p.Published.Equal(time.Date(2026, 1, 5, 17, 2, 0, 0, content.Pacific)) {
			t.Fatalf("the listing's publish time fills the sheet's blank: %+v", p)
		}
	})

	t.Run("an unknown listed Post is its own Piece outside any Batch", func(t *testing.T) {
		data := sheet(t)
		writeRaw(t, data, "raw/rawtest/2026-01-13/090000-list.json", `{"at":"2026-01-13T09:00:00-08:00","posts":[
			{"platform":"youtube","key":"Ab_c-9","url":"https://example.com/youtube/b1","published":"2026-01-12T09:00:00-08:00"}]}`)
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		p, ok := postByID(set, "youtubeAbc9-youtube")
		if !ok || p.Batch != "" || p.Piece != "youtubeAbc9" || p.URL != "https://example.com/youtube/b1" || p.Published == nil {
			t.Fatalf("new post %+v (found %v) in %v", p, ok, set.Posts)
		}
	})

	t.Run("a collected read finds its Post by link", func(t *testing.T) {
		data := sheet(t)
		writeRaw(t, data, "raw/rawtest/2026-01-13/090000-read.json", `{"at":"2026-01-13T09:00:00-08:00","followers":1200,"reads":[
			{"url":"https://example.com/tiktok/a2","views":5200}]}`)
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		var found bool
		for _, r := range set.Reads {
			if r.Path == "raw/rawtest/2026-01-13/090000-read.json" {
				v, _ := r.Numbers.Get("views")
				found = r.Post == "t01-A2-tiktok" && v == 5200
			}
		}
		if !found {
			t.Fatalf("no read of t01-A2-tiktok in %+v", set.Reads)
		}
		if len(set.Totals) != 1 || set.Totals[0].Value != 1200 {
			t.Fatalf("totals %+v", set.Totals)
		}
	})

	t.Run("a read of an unknown link is refused", func(t *testing.T) {
		data := sheet(t)
		writeRaw(t, data, "raw/rawtest/2026-01-13/090000-read.json", `{"at":"2026-01-13T09:00:00-08:00","reads":[{"url":"https://example.com/nowhere","views":1}]}`)
		if _, err := Load(data); err == nil || !strings.Contains(err.Error(), "https://example.com/nowhere") {
			t.Fatalf("want an unknown link error, got %v", err)
		}
	})

	t.Run("watch links with different videos are different Posts", func(t *testing.T) {
		if LinkKey("https://www.youtube.com/watch?v=A&t=3") == LinkKey("https://youtube.com/watch?v=B") {
			t.Fatal("two videos share a link key")
		}
		if LinkKey("https://www.youtube.com/watch?v=A&t=3") != LinkKey("https://youtube.com/watch?v=A") {
			t.Fatal("one video has two link keys")
		}
	})

	t.Run("a Post listed again under another link stays one Post", func(t *testing.T) {
		data := sheet(t)
		writeRaw(t, data, "raw/rawtest/2026-01-12/090000-list.json", `{"at":"2026-01-12T09:00:00-08:00","posts":[
			{"platform":"youtube","key":"b1","url":"https://example.com/youtube/b1","published":"2026-01-12T09:00:00-08:00"}]}`)
		writeRaw(t, data, "raw/rawtest/2026-01-13/090000-list.json", `{"at":"2026-01-13T09:00:00-08:00","posts":[
			{"platform":"youtube","key":"b1","url":"https://example.com/shorts/b1","published":"2026-01-12T09:00:00-08:00"}],
			"reads":[{"url":"https://example.com/shorts/b1","views":5}]}`)
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(set.Posts) != 7 {
			t.Fatalf("got %d posts, want the sheet's 6 and b1", len(set.Posts))
		}
	})

	t.Run("an account total listed twice is refused before it is kept", func(t *testing.T) {
		day := time.Date(2026, 1, 12, 0, 0, 0, 0, content.Pacific)
		RegisterParser("rawtesttwice", func([]byte, string) (Collected, error) {
			a := AccountTotal{Platform: content.TikTok, Metric: "followers", Value: 1, From: day, Through: day, ReadAt: now, Source: content.API}
			return Collected{Totals: []AccountTotal{a, a}}, nil
		})
		data := t.TempDir()
		if _, _, err := WriteCollected(data, "rawtesttwice", "list.json", []byte(`{}`), now); err == nil || !strings.Contains(err.Error(), "twice") {
			t.Fatalf("want a duplicate total error, got %v", err)
		}
		if _, err := os.Stat(filepath.Join(data, "raw")); !os.IsNotExist(err) {
			t.Fatalf("a refused response was kept: %v", err)
		}
	})

	t.Run("two responses archived in the same second get their own names", func(t *testing.T) {
		data := t.TempDir()
		first, _, err := WriteCollected(data, "rawtest", "list.json", []byte(`{"at":"2026-01-13T09:00:00-08:00","followers":1}`), now)
		if err != nil {
			t.Fatal(err)
		}
		second, _, err := WriteCollected(data, "rawtest", "list.json", []byte(`{"at":"2026-01-13T09:00:00-08:00","followers":2}`), now)
		if err != nil || second == first || second != strings.TrimSuffix(first, ".json")+"-2.json" {
			t.Fatalf("first %s, second %s (%v)", first, second, err)
		}
		if _, _, err := WriteCollected(data, "rawtest", "list.json", []byte(`{"at":"2026-01-13T09:00:00-08:00","followers":1}`), now); err == nil {
			t.Fatal("the same response archived twice was kept twice")
		}
	})

	t.Run("a source with no parser is refused", func(t *testing.T) {
		if _, err := Parse("nosuchsource", []byte(`{}`), "raw/nosuchsource/2026-01-13/x.json"); err == nil {
			t.Fatal("want an error for a source with no parser")
		}
	})
}

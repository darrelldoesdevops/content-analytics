package raw

import (
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func at(t *testing.T, s string) *time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatal(err)
	}
	return &v
}

func plannedPost(t *testing.T, piece string, platform content.Platform, planned string) SheetPost {
	id := content.NewPieceID("b01", piece)
	return SheetPost{Post: content.Post{ID: id.Post(platform), Piece: id, Batch: "b01", PieceName: piece, Platform: platform, Planned: at(t, planned)}, Path: "raw/sheet/2026-01-04/b01.csv"}
}

func listedReel(t *testing.T, key, published string) Listed {
	return Listed{Platform: content.Instagram, Key: key, URL: "https://example.com/instagram/" + key, PublishedAt: at(t, published), Path: "raw/fake/2026-01-06/list.json"}
}

func collectorRead(t *testing.T, key string, views float64) Read {
	var n content.Numbers
	n.Set("views", views)
	return Read{Path: "raw/fake/2026-01-07/read.json", URL: "https://example.com/instagram/" + key, ReadAt: *at(t, "2026-01-07T09:00:00-08:00"), AsOf: *at(t, "2026-01-07T09:00:00-08:00"), Kind: content.Poll, Source: content.API, Numbers: n}
}

func post(t *testing.T, set Set, id content.PostID) content.Post {
	t.Helper()
	for _, p := range set.Posts {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no Post %s in %v", id, set.Posts)
	return content.Post{}
}

func place(t *testing.T, parts Parts) (Set, []Placed) {
	t.Helper()
	set, err := Assemble(parts)
	if err != nil {
		t.Fatal(err)
	}
	return set, PlaceStrays(set)
}

func placed(ps []Placed, stray content.PostID) Placed {
	for _, p := range ps {
		if p.Stray == stray {
			return p
		}
	}
	return Placed{}
}

func TestListedByPlannedTime(t *testing.T) {
	t.Run("loading never matches by time; the pass records the one Piece planned within 15 minutes", func(t *testing.T) {
		parts := Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-01-05T17:00:00-08:00"), plannedPost(t, "D2", content.Instagram, "2026-01-06T17:00:00-08:00")},
			Listed: []Listed{listedReel(t, "r1", "2026-01-05T17:12:00-08:00")},
			Reads:  []Read{collectorRead(t, "r1", 300)},
		}
		set, ps := place(t, parts)
		if post(t, set, "b01-D1-instagram").URL != "" || post(t, set, "instagramr1-instagram").URL == "" {
			t.Fatalf("loading matched by time: %v", set.Posts)
		}
		p := placed(ps, "instagramr1-instagram")
		if !p.Matched || p.Post != "b01-D1-instagram" || p.Piece != "b01-D1" || !strings.Contains(p.Note, "planned 2026-01-05 17:00 PT") {
			t.Fatalf("placed %+v", p)
		}

		parts.Links = []Link{{Piece: p.Piece, Platform: p.Platform, URL: p.URL, Source: PlannedTime, EnteredAt: *at(t, "2026-01-06T09:00:00-08:00"), Path: "raw/link/m.json"}}
		set, ps = place(t, parts)
		if len(set.Posts) != 2 || len(ps) != 0 {
			t.Fatalf("the recorded match left a Piece of its own: %v %v", set.Posts, ps)
		}
		d1 := post(t, set, "b01-D1-instagram")
		if d1.URL != "https://example.com/instagram/r1" || !d1.Published.Equal(*at(t, "2026-01-05T17:12:00-08:00")) {
			t.Fatalf("D1 on Instagram is %+v", d1)
		}
		if len(set.Reads) != 1 || set.Reads[0].Post != "b01-D1-instagram" {
			t.Fatalf("the collector read went to %v", set.Reads)
		}
	})

	t.Run("exactly 15 minutes matches, a second more does not", func(t *testing.T) {
		_, ps := place(t, Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-01-05T17:00:00-08:00")},
			Listed: []Listed{listedReel(t, "r1", "2026-01-05T17:15:00-08:00")},
		})
		if !placed(ps, "instagramr1-instagram").Matched {
			t.Fatal("15 minutes after did not match")
		}
		_, ps = place(t, Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-01-05T17:00:00-08:00")},
			Listed: []Listed{listedReel(t, "r1", "2026-01-05T16:44:59-08:00")},
		})
		if p := placed(ps, "instagramr1-instagram"); p.Matched || !strings.Contains(p.Note, "no Piece on instagram planned within 15 minutes of 2026-01-05 16:44 PT") {
			t.Fatalf("15 minutes and a second before: %+v", p)
		}
	})

	t.Run("compares instants across a DST change and time zones", func(t *testing.T) {
		_, ps := place(t, Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-03-08T01:55:00-08:00")},
			Listed: []Listed{listedReel(t, "r1", "2026-03-08T10:05:00Z")},
		})
		if p := placed(ps, "instagramr1-instagram"); !p.Matched || !strings.Contains(p.Note, "planned 2026-03-08 01:55 PT, published 2026-03-08 03:05 PT") {
			t.Fatalf("10 minutes apart across spring forward: %+v", p)
		}
		_, ps = place(t, Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-11-01T01:50:00-07:00")},
			Listed: []Listed{listedReel(t, "r1", "2026-11-01T01:50:00-08:00")},
		})
		if p := placed(ps, "instagramr1-instagram"); p.Matched {
			t.Fatalf("the same wall clock an hour apart in fall back matched: %+v", p)
		}
	})

	t.Run("two Pieces planned within 15 minutes leave it its own Piece", func(t *testing.T) {
		_, ps := place(t, Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-01-05T17:00:00-08:00"), plannedPost(t, "D2", content.Instagram, "2026-01-05T17:20:00-08:00")},
			Listed: []Listed{listedReel(t, "r1", "2026-01-05T17:10:00-08:00")},
		})
		if p := placed(ps, "instagramr1-instagram"); p.Matched || !strings.Contains(p.Note, "2 Pieces on instagram planned within 15 minutes") || !strings.Contains(p.Note, "b01-D1, b01-D2") {
			t.Fatalf("placed %+v", p)
		}
	})

	t.Run("no Piece in time, another Platform or one already linked leaves it its own Piece", func(t *testing.T) {
		linked := plannedPost(t, "D3", content.Instagram, "2026-01-05T17:00:00-08:00")
		linked.URL = "https://example.com/instagram/known"
		_, ps := place(t, Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-01-05T16:44:00-08:00"), plannedPost(t, "D2", content.TikTok, "2026-01-05T17:00:00-08:00"), linked},
			Listed: []Listed{listedReel(t, "r1", "2026-01-05T17:00:00-08:00")},
		})
		if p := placed(ps, "instagramr1-instagram"); p.Matched || !strings.Contains(p.Note, "no Piece on instagram planned within 15 minutes of 2026-01-05 17:00 PT") {
			t.Fatalf("placed %+v", p)
		}
	})

	t.Run("a link it already has comes first, on its own Platform only", func(t *testing.T) {
		known := plannedPost(t, "D2", content.Instagram, "2026-01-06T17:00:00-08:00")
		known.URL = "https://example.com/instagram/r1"
		other := plannedPost(t, "D3", content.TikTok, "2026-01-06T17:00:00-08:00")
		other.URL = "https://example.com/instagram/r2"
		set, ps := place(t, Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-01-05T17:00:00-08:00"), known, other},
			Listed: []Listed{listedReel(t, "r1", "2026-01-05T17:00:00-08:00"), listedReel(t, "r2", "2026-01-09T17:00:00-08:00")},
		})
		if len(ps) != 1 || ps[0].Stray != "instagramr2-instagram" {
			t.Fatalf("placed %+v", ps)
		}
		if post(t, set, "instagramr2-instagram").Platform != content.Instagram {
			t.Fatal("an Instagram listing attached to a TikTok Post")
		}
	})

	t.Run("a Piece of its own with typed reads is not moved by time", func(t *testing.T) {
		var n content.Numbers
		n.Set("views", 12)
		typed := Read{Path: "raw/manual/2026-01-07/x.json", Post: "instagramr1-instagram", ReadAt: *at(t, "2026-01-07T09:00:00-08:00"), AsOf: *at(t, "2026-01-07T09:00:00-08:00"), Kind: content.Poll, Source: content.Manual, Numbers: n}
		_, ps := place(t, Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-01-05T17:00:00-08:00")},
			Listed: []Listed{listedReel(t, "r1", "2026-01-05T17:05:00-08:00")},
			Reads:  []Read{typed},
		})
		if p := placed(ps, "instagramr1-instagram"); p.Matched || !strings.Contains(p.Note, "ca link") {
			t.Fatalf("placed %+v", p)
		}
	})
}

func TestPlatformOf(t *testing.T) {
	for link, want := range map[string]content.Platform{
		"https://www.instagram.com/reel/DgTmbefDtZ2/": content.Instagram,
		"https://www.tiktok.com/@someone/video/1":     content.TikTok,
		"https://m.youtube.com/watch?v=abc":           content.YouTube,
		"https://youtu.be/abc":                        content.YouTube,
		"https://example.com/instagram/a1":            "",
	} {
		if got, _ := PlatformOf(link); got != want {
			t.Errorf("%s: %q, want %q", link, got, want)
		}
	}
}

func TestLinkByHand(t *testing.T) {
	entered := func(s string) time.Time { return *at(t, s) }

	t.Run("a later link replaces an earlier one", func(t *testing.T) {
		set, err := Assemble(Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-01-05T17:00:00-08:00")},
			Links: []Link{
				{Piece: "b01-D1", Platform: content.Instagram, URL: "https://example.com/instagram/wrong", EnteredAt: entered("2026-01-06T09:00:00-08:00"), Path: "raw/link/a.json"},
				{Piece: "b01-D1", Platform: content.Instagram, URL: "https://example.com/instagram/r1", EnteredAt: entered("2026-01-06T09:05:00-08:00"), Path: "raw/link/b.json"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if p := post(t, set, "b01-D1-instagram"); p.URL != "https://example.com/instagram/r1" {
			t.Fatalf("D1 on Instagram links %s", p.URL)
		}
	})

	t.Run("linking merges a Piece an earlier pass made", func(t *testing.T) {
		parts := Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-01-05T17:00:00-08:00"), plannedPost(t, "D2", content.Instagram, "2026-01-05T17:10:00-08:00")},
			Listed: []Listed{listedReel(t, "r1", "2026-01-05T17:05:00-08:00")},
			Reads:  []Read{collectorRead(t, "r1", 300)},
		}
		before, err := Assemble(parts)
		if err != nil {
			t.Fatal(err)
		}
		post(t, before, "instagramr1-instagram")

		parts.Links = []Link{{Piece: "b01-D2", Platform: content.Instagram, URL: "https://www.example.com/instagram/r1/", EnteredAt: entered("2026-01-08T09:00:00-08:00"), Path: "raw/link/c.json"}}
		after, err := Assemble(parts)
		if err != nil {
			t.Fatal(err)
		}
		if len(after.Posts) != 2 {
			t.Fatalf("the Piece of its own stayed: %v", after.Posts)
		}
		p := post(t, after, "b01-D2-instagram")
		if p.Published == nil || !p.Published.Equal(*at(t, "2026-01-05T17:05:00-08:00")) {
			t.Fatalf("D2 on Instagram is %+v", p)
		}
		if len(after.Reads) != 1 || after.Reads[0].Post != "b01-D2-instagram" {
			t.Fatalf("the collector read went to %v", after.Reads)
		}
	})

	t.Run("a later link of the same URL to another Post takes it over", func(t *testing.T) {
		set, err := Assemble(Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.Instagram, "2026-01-05T17:00:00-08:00"), plannedPost(t, "D2", content.Instagram, "2026-01-06T17:00:00-08:00")},
			Listed: []Listed{listedReel(t, "r1", "2026-01-05T17:05:00-08:00")},
			Reads:  []Read{collectorRead(t, "r1", 300)},
			Links: []Link{
				{Piece: "b01-D1", Platform: content.Instagram, URL: "https://example.com/instagram/r1", Source: PlannedTime, EnteredAt: entered("2026-01-06T09:00:00-08:00"), Path: "raw/link/e.json"},
				{Piece: "b01-D2", Platform: content.Instagram, URL: "https://example.com/instagram/r1", EnteredAt: entered("2026-01-06T09:05:00-08:00"), Path: "raw/link/f.json"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if post(t, set, "b01-D1-instagram").URL != "" || post(t, set, "b01-D2-instagram").URL != "https://example.com/instagram/r1" {
			t.Fatalf("posts %v", set.Posts)
		}
		if len(set.Reads) != 1 || set.Reads[0].Post != "b01-D2-instagram" {
			t.Fatalf("the collector read went to %v", set.Reads)
		}
	})

	t.Run("a link gives a known Piece a Post on a new Platform", func(t *testing.T) {
		set, err := Assemble(Parts{
			Sheets: []SheetPost{plannedPost(t, "D1", content.TikTok, "2026-01-05T17:00:00-08:00")},
			Links:  []Link{{Piece: "b01-D1", Platform: content.Instagram, URL: "https://example.com/instagram/r1", EnteredAt: entered("2026-01-06T09:00:00-08:00"), Path: "raw/link/d.json"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if p := post(t, set, "b01-D1-instagram"); p.Batch != "b01" || p.PieceName != "D1" || p.URL != "https://example.com/instagram/r1" {
			t.Fatalf("D1 on Instagram is %+v", p)
		}
	})

	t.Run("a typed read moves by replacing it only where a link moved it", func(t *testing.T) {
		var n content.Numbers
		n.Set("views", 12)
		old := Read{Path: "raw/manual/2026-01-07/old.json", Post: "instagramr1-instagram", ReadAt: *at(t, "2026-01-07T09:00:00-08:00"), AsOf: *at(t, "2026-01-07T09:00:00-08:00"), Kind: content.Poll, Source: content.Manual, Numbers: n}
		moved := old
		moved.Path, moved.Post, moved.Replaces = "raw/manual/2026-01-08/new.json", "b01-D1-instagram", old.Path
		other := moved
		other.Path, other.Post = "raw/manual/2026-01-08/other.json", "b01-D1-tiktok"
		move := map[[2]content.PostID]bool{{old.Post, moved.Post}: true}
		if _, err := dropReplaced([]Read{old, moved}, move); err != nil {
			t.Fatal(err)
		}
		if _, err := dropReplaced([]Read{old, moved}, nil); err == nil {
			t.Fatal("a read moved to another Post that no link moved")
		}
		if _, err := dropReplaced([]Read{old, other}, move); err == nil {
			t.Fatal("a read moved to another Post than the link's")
		}
	})
}

func TestLinkFile(t *testing.T) {
	data := t.TempDir()
	l := Link{Piece: "b01-D1", Platform: content.Instagram, URL: "https://example.com/instagram/r1", EnteredAt: time.Date(2026, 1, 6, 9, 0, 0, 0, content.Pacific)}
	rel, err := WriteLink(data, l)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(rel, "raw/link/2026-01-06/") {
		t.Fatalf("archived as %s", rel)
	}
	p, err := ArchivedParts(data, rel)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Links) != 1 || p.Links[0].URL != l.URL || p.Links[0].Path != rel || !p.Links[0].EnteredAt.Equal(l.EnteredAt) {
		t.Fatalf("read back %+v", p.Links)
	}
	if _, err := ParseLink([]byte(`{"piece":"b01-D1","platform":"instagram","url":"example.com/r1","entered_at":"2026-01-06T09:00:00.000-08:00"}`), "x"); err == nil {
		t.Fatal("a link without a scheme was accepted")
	}
}

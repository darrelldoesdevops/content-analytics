package raw

import (
	"maps"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func historyPost(t *testing.T, batch, name, url, published string) SheetPost {
	id := content.NewPieceID(batch, name)
	return SheetPost{Post: content.Post{ID: id.Post(content.TikTok), Piece: id, Batch: batch, PieceName: name, Platform: content.TikTok, URL: url, Published: at(t, published)}, Path: "raw/sheet/2026-01-20/" + batch + "-090000.csv"}
}

func sheetRead(t *testing.T, post content.PostID, views float64) Read {
	var n content.Numbers
	n.Set("views", views)
	observed := *at(t, "2026-01-20T09:00:00-08:00")
	return Read{Path: "raw/sheet/2026-01-20/h01-090000.csv", Post: post, ReadAt: observed, AsOf: observed, Kind: content.Poll, Source: content.Manual, Numbers: n}
}

func registered(t *testing.T, batch, name string, links map[content.Platform]string) []PieceLabels {
	return []PieceLabels{{Piece: content.NewPieceID(batch, name), Batch: batch, Name: name, Labels: map[content.Dimension]string{}, Links: links, RegisteredAt: *at(t, "2026-01-20T10:00:00-08:00")}}
}

func assemble(t *testing.T, p Parts) Set {
	t.Helper()
	set, err := Assemble(p)
	if err != nil {
		t.Fatal(err)
	}
	return set
}

func hasPost(set Set, id content.PostID) bool {
	for _, p := range set.Posts {
		if p.ID == id {
			return true
		}
	}
	return false
}

func readsOf(set Set, id content.PostID) int {
	n := 0
	for _, r := range set.Reads {
		if r.Post == id {
			n++
		}
	}
	return n
}

func TestHistoryTakeover(t *testing.T) {
	const h1 = "https://example.com/tiktok/h1"
	tiktok := func(url string) map[content.Platform]string { return map[content.Platform]string{content.TikTok: url} }

	t.Run("a registered Piece takes over a history Batch's Post by link, with its publish time and reads", func(t *testing.T) {
		set := assemble(t, Parts{
			Sheets:        []SheetPost{historyPost(t, "h01", "v1", h1, "2025-12-01T17:00:00-08:00"), historyPost(t, "h01", "v2", "https://example.com/tiktok/h2", "2025-12-08T17:00:00-08:00")},
			Reads:         []Read{sheetRead(t, "h01-v1-tiktok", 5000), sheetRead(t, "h01-v2-tiktok", 3000)},
			Registrations: [][]PieceLabels{registered(t, "t11", "K1", tiktok("https://www.example.com/tiktok/h1/"))},
		})
		if hasPost(set, "h01-v1-tiktok") {
			t.Fatalf("the history Post is still there: %v", set.Posts)
		}
		k1 := post(t, set, "t11-K1-tiktok")
		if k1.Published == nil || !k1.Published.Equal(*at(t, "2025-12-01T17:00:00-08:00")) || k1.URL != "https://www.example.com/tiktok/h1/" || k1.Batch != "t11" {
			t.Fatalf("t11-K1-tiktok is %+v", k1)
		}
		if readsOf(set, "t11-K1-tiktok") != 1 || readsOf(set, "h01-v1-tiktok") != 0 || readsOf(set, "h01-v2-tiktok") != 1 || !hasPost(set, "h01-v2-tiktok") {
			t.Fatalf("reads %+v", set.Reads)
		}
		if want := map[content.PostID]content.PostID{"h01-v1-tiktok": "t11-K1-tiktok"}; !maps.Equal(set.TakenOver, want) {
			t.Fatalf("taken over %v, want %v", set.TakenOver, want)
		}
	})

	t.Run("a read may replace one that moved with a takeover, and only that one", func(t *testing.T) {
		typo := sheetRead(t, "h01-v1-tiktok", 47000)
		typo.Path = "raw/manual/2026-01-20/typo.json"
		other := sheetRead(t, "h01-v2-tiktok", 3000)
		other.Path = "raw/manual/2026-01-20/other.json"
		fix := sheetRead(t, "t11-K1-tiktok", 48000)
		fix.Path, fix.Replaces = "raw/manual/2026-01-20/fix.json", typo.Path
		parts := Parts{
			Sheets:        []SheetPost{historyPost(t, "h01", "v1", h1, "2025-12-01T17:00:00-08:00"), historyPost(t, "h01", "v2", "https://example.com/tiktok/h2", "2025-12-08T17:00:00-08:00")},
			Reads:         []Read{typo, other, fix},
			Registrations: [][]PieceLabels{registered(t, "t11", "K1", tiktok(h1))},
		}
		set := assemble(t, parts)
		if len(set.Reads) != 2 || readsOf(set, "t11-K1-tiktok") != 1 || readsOf(set, "h01-v2-tiktok") != 1 {
			t.Fatalf("reads %+v", set.Reads)
		}
		if !set.Moves[[2]content.PostID{"h01-v1-tiktok", "t11-K1-tiktok"}] {
			t.Fatalf("moves %v", set.Moves)
		}
		fix.Replaces = other.Path
		parts.Reads = []Read{typo, other, fix}
		if _, err := Assemble(parts); err == nil || !strings.Contains(err.Error(), "fix.json replaces raw/manual/2026-01-20/other.json, a read of another Post that no link moved here") {
			t.Fatalf("a read replaced one of a Post nothing moved: %v", err)
		}
	})

	t.Run("the taker keeps a publish time of its own", func(t *testing.T) {
		own := sheetRead(t, "t11-K1-tiktok", 10)
		own.Path, own.EnteredAt, own.PublishedAt = "raw/manual/2026-01-20/k1.json", at(t, "2026-01-20T11:00:00-08:00"), at(t, "2025-12-02T08:00:00-08:00")
		set := assemble(t, Parts{
			Sheets:        []SheetPost{historyPost(t, "h01", "v1", h1, "2025-12-01T17:00:00-08:00")},
			Reads:         []Read{sheetRead(t, "h01-v1-tiktok", 5000), own},
			Registrations: [][]PieceLabels{registered(t, "t11", "K1", tiktok(h1))},
		})
		if k1 := post(t, set, "t11-K1-tiktok"); !k1.Published.Equal(*own.PublishedAt) || readsOf(set, "t11-K1-tiktok") != 2 {
			t.Fatalf("t11-K1-tiktok is %+v with reads %+v", k1, set.Reads)
		}
	})

	t.Run("a Post in a release Batch is not taken over", func(t *testing.T) {
		release := plannedPost(t, "D1", content.TikTok, "2026-01-05T17:00:00-08:00")
		release.URL = h1
		set := assemble(t, Parts{
			Sheets:        []SheetPost{release},
			Reads:         []Read{sheetRead(t, "b01-D1-tiktok", 5000)},
			Registrations: [][]PieceLabels{registered(t, "t11", "K1", tiktok(h1))},
		})
		if !hasPost(set, "b01-D1-tiktok") || readsOf(set, "b01-D1-tiktok") != 1 || len(set.TakenOver) != 0 {
			t.Fatalf("posts %v, reads %+v, taken over %v", set.Posts, set.Reads, set.TakenOver)
		}
	})

	t.Run("a sheet Batch a pieces.json registers is a release Batch", func(t *testing.T) {
		set := assemble(t, Parts{
			Sheets:        []SheetPost{historyPost(t, "h01", "v1", h1, "2025-12-01T17:00:00-08:00")},
			Reads:         []Read{sheetRead(t, "h01-v1-tiktok", 5000)},
			Registrations: [][]PieceLabels{registered(t, "h01", "v9", nil), registered(t, "t11", "K1", tiktok(h1))},
		})
		if !hasPost(set, "h01-v1-tiktok") || len(set.TakenOver) != 0 {
			t.Fatalf("posts %v, taken over %v", set.Posts, set.TakenOver)
		}
	})

	t.Run("a history Post two Posts link to, one on another Platform links to, or with no link, stays", func(t *testing.T) {
		for name, c := range map[string]struct {
			link string
			regs [][]PieceLabels
		}{
			"two":     {h1, [][]PieceLabels{registered(t, "t11", "K1", tiktok(h1)), registered(t, "t12", "K1", tiktok(h1))}},
			"other":   {h1, [][]PieceLabels{registered(t, "t11", "K1", map[content.Platform]string{content.YouTube: h1})}},
			"no link": {"", nil},
		} {
			set := assemble(t, Parts{
				Sheets:        []SheetPost{historyPost(t, "h01", "v1", c.link, "2025-12-01T17:00:00-08:00"), plannedPost(t, "D1", content.TikTok, "2026-01-05T17:00:00-08:00")},
				Reads:         []Read{sheetRead(t, "h01-v1-tiktok", 5000)},
				Registrations: c.regs,
			})
			if !hasPost(set, "h01-v1-tiktok") || readsOf(set, "h01-v1-tiktok") != 1 || len(set.TakenOver) != 0 {
				t.Fatalf("%s: posts %v, taken over %v", name, set.Posts, set.TakenOver)
			}
		}
	})
}

func TestDropReplaced(t *testing.T) {
	typo := sheetRead(t, "t11-K1-tiktok", 47000)
	typo.Path = "raw/manual/2026-01-20/typo.json"
	fix := sheetRead(t, "t11-K1-tiktok", 48000)
	fix.Path, fix.Replaces = "raw/manual/2026-01-20/fix.json", typo.Path
	kept, err := dropReplaced([]Read{typo, fix}, nil)
	if err != nil || len(kept) != 1 || kept[0].Path != fix.Path {
		t.Fatalf("kept %+v (%v)", kept, err)
	}
	fix.Replaces = "raw/manual/2026-01-20/gone.json"
	if _, err := dropReplaced([]Read{fix}, nil); err == nil || !strings.Contains(err.Error(), "replaces raw/manual/2026-01-20/gone.json, which is not a Raw read") {
		t.Fatalf("got %v", err)
	}
}

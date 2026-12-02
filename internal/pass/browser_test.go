package pass_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func TestBrowserReadsPerNumber(t *testing.T) {
	published := time.Date(2026, 1, 5, 17, 0, 0, 0, content.Pacific)
	post := content.Post{ID: "d01-D1-instagram", Piece: "d01-D1", Platform: content.Instagram, URL: "https://www.instagram.com/reel/EXAMPLED1/", Published: &published}
	at7d := time.Date(2026, 1, 12, 18, 0, 0, 0, content.Pacific)
	now := time.Date(2026, 1, 13, 9, 0, 0, 0, content.Pacific)
	read := func(src content.Source, nums map[content.Metric]float64) raw.Read {
		r := raw.Read{Post: post.ID, ReadAt: at7d, AsOf: at7d, Kind: content.Poll, Source: src}
		for m, v := range nums {
			r.Numbers.Set(m, v)
		}
		return r
	}
	collected := map[content.Platform][]content.Metric{content.Instagram: {"views", "accounts_reached", "likes", "comments", "shares", "saves", "reposts"}}
	wanted := func(reads ...raw.Read) string {
		var out []string
		for _, w := range pass.BrowserReads(raw.Set{Posts: []content.Post{post}, Reads: reads}, collected, now) {
			out = append(out, fmt.Sprintf("%s %s: %s", w.Post.ID, w.CheckIn.Name, fmt.Sprint(w.Numbers)))
		}
		return strings.Join(out, "; ")
	}

	api := read(content.API, map[content.Metric]float64{"views": 900, "likes": 40})
	if got, want := wanted(api), "d01-D1-instagram 7d: [follows_attributed average_watch_seconds]"; got != want {
		t.Fatalf("with an API read: %q, want %q", got, want)
	}
	follows := read(content.Manual, map[content.Metric]float64{"follows_attributed": 3})
	if got, want := wanted(api, follows), "d01-D1-instagram 7d: [average_watch_seconds]"; got != want {
		t.Fatalf("with follows read: %q, want %q", got, want)
	}
	watch := read(content.Manual, map[content.Metric]float64{"average_watch_seconds": 6.5})
	if got := wanted(api, follows, watch); got != "" {
		t.Fatalf("every browser number read, still listed: %q", got)
	}
}

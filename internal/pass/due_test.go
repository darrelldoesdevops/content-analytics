package pass_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func dueNames(due []pass.Due) []string {
	var out []string
	for _, d := range due {
		out = append(out, fmt.Sprintf("%s %s", d.Post.ID, d.CheckIn.Name))
	}
	return out
}

func TestDueReads(t *testing.T) {
	published := time.Date(2026, 1, 5, 17, 0, 0, 0, content.Pacific)
	post := content.Post{ID: "t01-A1-tiktok", Piece: "t01-A1", Platform: content.TikTok, URL: "https://example.com/tiktok/a1", Published: &published}
	all := content.Platforms

	edges := []struct {
		age  time.Duration
		want string
	}{
		{24*time.Hour - time.Nanosecond, ""},
		{24 * time.Hour, "t01-A1-tiktok 24h"},
		{48 * time.Hour, "t01-A1-tiktok 24h"},
		{48*time.Hour + time.Nanosecond, ""},
		{7*24*time.Hour - time.Nanosecond, ""},
		{7 * 24 * time.Hour, "t01-A1-tiktok 7d"},
		{9 * 24 * time.Hour, "t01-A1-tiktok 7d"},
		{9*24*time.Hour + time.Nanosecond, ""},
		{28*24*time.Hour - time.Nanosecond, ""},
		{28 * 24 * time.Hour, "t01-A1-tiktok 28d"},
		{35 * 24 * time.Hour, "t01-A1-tiktok 28d"},
		{35*24*time.Hour + time.Nanosecond, ""},
	}
	for _, e := range edges {
		t.Run(fmt.Sprintf("at age %s", e.age), func(t *testing.T) {
			got := dueNames(pass.DueReads(raw.Set{Posts: []content.Post{post}}, all, published.Add(e.age)))
			want := []string{}
			if e.want != "" {
				want = []string{e.want}
			}
			if fmt.Sprint(got) != fmt.Sprint(want) {
				t.Fatalf("due %v, want %v", got, want)
			}
		})
	}

	read := func(age time.Duration, source content.Source) raw.Read {
		var n content.Numbers
		n.Set("views", 10)
		at := published.Add(age)
		return raw.Read{Path: "raw/x/x.json", Post: post.ID, ReadAt: at, AsOf: at, Kind: content.Poll, Source: source, Numbers: n}
	}
	now := published.Add(8 * 24 * time.Hour)

	t.Run("a collector read inside the Check-in serves it", func(t *testing.T) {
		set := raw.Set{Posts: []content.Post{post}, Reads: []raw.Read{read(7*24*time.Hour+time.Hour, content.API)}}
		if got := pass.DueReads(set, all, now); len(got) != 0 {
			t.Fatalf("due %v, want none", dueNames(got))
		}
	})

	t.Run("a read before the Check-in's age does not serve it", func(t *testing.T) {
		set := raw.Set{Posts: []content.Post{post}, Reads: []raw.Read{read(7*24*time.Hour-time.Minute, content.API)}}
		if got := dueNames(pass.DueReads(set, all, now)); fmt.Sprint(got) != "[t01-A1-tiktok 7d]" {
			t.Fatalf("due %v", got)
		}
	})

	t.Run("a views-only manual read leaves the 7d numbers it lacks due", func(t *testing.T) {
		set := raw.Set{Posts: []content.Post{post}, Reads: []raw.Read{read(7*24*time.Hour+time.Hour, content.Manual)}}
		if got := dueNames(pass.DueReads(set, all, now)); fmt.Sprint(got) != "[t01-A1-tiktok 7d]" {
			t.Fatalf("due %v", got)
		}
	})

	t.Run("a views-only manual read serves the views-only 24h Check-in", func(t *testing.T) {
		set := raw.Set{Posts: []content.Post{post}, Reads: []raw.Read{read(25*time.Hour, content.Manual)}}
		if got := pass.DueReads(set, all, published.Add(30*time.Hour)); len(got) != 0 {
			t.Fatalf("due %v", dueNames(got))
		}
	})

	t.Run("a Post with no publish time is never due", func(t *testing.T) {
		unknown := post
		unknown.Published = nil
		if got := pass.DueReads(raw.Set{Posts: []content.Post{unknown}}, all, now); len(got) != 0 {
			t.Fatalf("due %v", dueNames(got))
		}
	})

	t.Run("a planned time counts until the Post is published", func(t *testing.T) {
		planned := post
		planned.Published, planned.Planned = nil, &published
		if got := dueNames(pass.DueReads(raw.Set{Posts: []content.Post{planned}}, all, now)); fmt.Sprint(got) != "[t01-A1-tiktok 7d]" {
			t.Fatalf("due %v", got)
		}
	})

	t.Run("a Post with no link is never due", func(t *testing.T) {
		linkless := post
		linkless.URL = ""
		if got := pass.DueReads(raw.Set{Posts: []content.Post{linkless}}, all, now); len(got) != 0 {
			t.Fatalf("due %v", dueNames(got))
		}
	})

	t.Run("only the collector's Platforms", func(t *testing.T) {
		if got := pass.DueReads(raw.Set{Posts: []content.Post{post}}, []content.Platform{content.YouTube}, now); len(got) != 0 {
			t.Fatalf("due %v", dueNames(got))
		}
	})
}

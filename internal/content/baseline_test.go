package content

import (
	"fmt"
	"testing"
	"time"
)

var start = time.Date(2026, 2, 1, 17, 0, 0, 0, Pacific)

func post(batch, name string, pl Platform, day int) Post {
	pub := start.AddDate(0, 0, day)
	piece := NewPieceID(batch, name)
	return Post{ID: piece.Post(pl), Piece: piece, Batch: batch, PieceName: name, Platform: pl, Published: &pub}
}

func readAt(p Post, checkIn string, nums map[Metric]*float64) []Observation {
	var c CheckIn
	for _, ci := range CheckIns {
		if ci.Name == checkIn {
			c = ci
		}
	}
	var out []Observation
	for m, v := range nums {
		o := Observation{Post: p.ID, CheckIn: c, Metric: m, Status: NotYetRead}
		if v != nil {
			o.Status, o.Number = Read, &Number{Post: p.ID, Metric: m, Value: *v}
		}
		out = append(out, o)
	}
	return out
}

func num(v float64) *float64 { return &v }

func judged(t *testing.T, all []Judged, post PostID, checkIn string, m Metric) Judged {
	t.Helper()
	for _, j := range all {
		if j.Post == post && j.CheckIn == checkIn && j.Metric == m {
			return j
		}
	}
	t.Fatalf("no %s %s %s", post, checkIn, m)
	return Judged{}
}

func missing(t *testing.T, all []Judged, post PostID, checkIn string, m Metric) {
	t.Helper()
	for _, j := range all {
		if j.Post == post && j.CheckIn == checkIn && j.Metric == m {
			t.Fatalf("%s %s %s should be missing, got %+v", post, checkIn, m, j)
		}
	}
}

func history(n int, views func(i int) *float64) ([]Post, []Observation) {
	var posts []Post
	var obs []Observation
	for i := 1; i <= n; i++ {
		p := post("h01", fmt.Sprintf("P%02d", i), TikTok, i)
		posts = append(posts, p)
		obs = append(obs, readAt(p, "7d", map[Metric]*float64{"views": views(i)})...)
	}
	return posts, obs
}

func TestJudge(t *testing.T) {
	t.Run("baseline is the median of the 30 most recent others, leaving out the batch", func(t *testing.T) {
		posts, obs := history(40, func(i int) *float64 { return num(float64(i * 100)) })
		q := post("j01", "Q1", TikTok, 50)
		sibling := post("j01", "Q2", TikTok, 51)
		posts = append(posts, q, sibling)
		obs = append(obs, readAt(q, "7d", map[Metric]*float64{"views": num(5100)})...)
		obs = append(obs, readAt(sibling, "7d", map[Metric]*float64{"views": num(999999)})...)

		j := judged(t, Judge(posts, obs), q.ID, "7d", "views")
		if j.BaselinePosts != 30 || j.Baseline == nil || *j.Baseline != 2550 {
			t.Fatalf("got %+v, want the median of P11..P40 (2500 and 2600 averaged) over 30 Posts", j)
		}
		if j.Multiple == nil || *j.Multiple != 2 {
			t.Fatalf("multiple %v, want 2", j.Multiple)
		}
	})

	t.Run("an odd count takes the middle value", func(t *testing.T) {
		posts, obs := history(7, func(i int) *float64 { return num(float64(i)) })
		q := post("j01", "Q1", TikTok, 50)
		posts = append(posts, q)
		obs = append(obs, readAt(q, "7d", map[Metric]*float64{"views": num(8)})...)
		j := judged(t, Judge(posts, obs), q.ID, "7d", "views")
		if j.BaselinePosts != 7 || *j.Baseline != 4 || *j.Multiple != 2 {
			t.Fatalf("got %+v", j)
		}
	})

	t.Run("a piece outside any batch leaves out only itself", func(t *testing.T) {
		posts, obs := history(6, func(i int) *float64 { return num(float64(i * 10)) })
		lone := post("", "L1", TikTok, 3)
		posts = append(posts, lone)
		obs = append(obs, readAt(lone, "7d", map[Metric]*float64{"views": num(70)})...)
		all := Judge(posts, obs)
		if j := judged(t, all, lone.ID, "7d", "views"); j.BaselinePosts != 2 || *j.Baseline != 15 {
			t.Fatalf("lone %+v, want P01 and P02, the batch Posts published before it", j)
		}
		if j := judged(t, all, "h01-P06-tiktok", "7d", "views"); j.BaselinePosts != 1 || *j.Baseline != 70 {
			t.Fatalf("P06 %+v, want only the lone Post: its own Batch is left out", j)
		}
	})

	t.Run("a post published later never enters the baseline", func(t *testing.T) {
		posts, obs := history(10, func(i int) *float64 { return num(float64(i)) })
		q := post("j01", "Q1", TikTok, 6)
		later := post("", "L1", TikTok, 7)
		same := post("", "L2", TikTok, 6)
		posts = append(posts, q, later, same)
		obs = append(obs, readAt(q, "7d", map[Metric]*float64{"views": num(6)})...)
		obs = append(obs, readAt(later, "7d", map[Metric]*float64{"views": num(999999)})...)
		obs = append(obs, readAt(same, "7d", map[Metric]*float64{"views": num(999999)})...)
		if j := judged(t, Judge(posts, obs), q.ID, "7d", "views"); j.BaselinePosts != 5 || *j.Baseline != 3 || *j.Multiple != 2 {
			t.Fatalf("got %+v, want only P01..P05, published before Q1", j)
		}
	})

	t.Run("a planned date ranks like a publish date", func(t *testing.T) {
		posts, obs := history(6, func(i int) *float64 { return num(float64(i)) })
		planned := start.AddDate(0, 0, 4)
		q := Post{ID: "j01-Q1-tiktok", Piece: "j01-Q1", Batch: "j01", PieceName: "Q1", Platform: TikTok, Planned: &planned}
		posts = append(posts, q)
		obs = append(obs, readAt(q, "7d", map[Metric]*float64{"views": num(4)})...)
		if j := judged(t, Judge(posts, obs), q.ID, "7d", "views"); j.BaselinePosts != 3 || *j.Baseline != 2 {
			t.Fatalf("got %+v, want P01..P03, published before Q1's planned date", j)
		}
	})

	t.Run("fewer than 5 posts or a baseline of 0 gives no multiple", func(t *testing.T) {
		posts, obs := history(4, func(i int) *float64 { return num(float64(i)) })
		q := post("j01", "Q1", TikTok, 50)
		posts = append(posts, q)
		obs = append(obs, readAt(q, "7d", map[Metric]*float64{"views": num(8)})...)
		if j := judged(t, Judge(posts, obs), q.ID, "7d", "views"); j.BaselinePosts != 4 || j.Baseline == nil || j.Multiple != nil {
			t.Fatalf("thin baseline %+v, want a baseline from 4 Posts and no multiple", j)
		}

		posts, obs = history(10, func(int) *float64 { return num(0) })
		posts = append(posts, q)
		obs = append(obs, readAt(q, "7d", map[Metric]*float64{"views": num(8)})...)
		if j := judged(t, Judge(posts, obs), q.ID, "7d", "views"); j.BaselinePosts != 10 || *j.Baseline != 0 || j.Multiple != nil {
			t.Fatalf("zero baseline %+v, want baseline 0 and no multiple", j)
		}
	})

	t.Run("no other post gives no baseline", func(t *testing.T) {
		q := post("j01", "Q1", TikTok, 50)
		j := judged(t, Judge([]Post{q}, readAt(q, "7d", map[Metric]*float64{"views": num(8)})), q.ID, "7d", "views")
		if j.BaselinePosts != 0 || j.Baseline != nil || j.Multiple != nil {
			t.Fatalf("got %+v", j)
		}
	})

	t.Run("a not-read observation never enters a baseline", func(t *testing.T) {
		posts, obs := history(12, func(i int) *float64 {
			if i%2 == 1 {
				return nil
			}
			return num(float64(i))
		})
		q := post("j01", "Q1", TikTok, 50)
		posts = append(posts, q)
		obs = append(obs, readAt(q, "7d", map[Metric]*float64{"views": num(14)})...)
		all := Judge(posts, obs)
		if j := judged(t, all, q.ID, "7d", "views"); j.BaselinePosts != 6 || *j.Baseline != 7 {
			t.Fatalf("got %+v, want the 6 read Posts (2..12, median 7)", j)
		}
		missing(t, all, "h01-P01-tiktok", "7d", "views")
	})

	t.Run("other platforms and check-ins stay apart", func(t *testing.T) {
		posts, obs := history(10, func(i int) *float64 { return num(float64(i)) })
		yt := post("j01", "Q1", YouTube, 50)
		posts = append(posts, yt)
		obs = append(obs, readAt(yt, "7d", map[Metric]*float64{"views": num(8)})...)
		obs = append(obs, readAt(posts[0], "28d", map[Metric]*float64{"views": num(8)})...)
		all := Judge(posts, obs)
		if j := judged(t, all, yt.ID, "7d", "views"); j.BaselinePosts != 0 {
			t.Fatalf("youtube %+v, want no TikTok Post in its baseline", j)
		}
		if j := judged(t, all, posts[0].ID, "28d", "views"); j.BaselinePosts != 0 {
			t.Fatalf("28d %+v, want no 7d read in its baseline", j)
		}
	})

	t.Run("per-view metrics exist only where both numbers are read", func(t *testing.T) {
		p := post("j01", "Q1", TikTok, 1)
		obs := readAt(p, "7d", map[Metric]*float64{"views": num(2000), "follows_attributed": num(30), "comments": nil, "likes": num(0)})
		all := Judge([]Post{p}, obs)
		if j := judged(t, all, p.ID, "7d", "follows_per_view"); j.Value != 1.5 {
			t.Fatalf("follows per view %v, want 1.5 (percent)", j.Value)
		}
		if j := judged(t, all, p.ID, "7d", "likes_per_view"); j.Value != 0 {
			t.Fatalf("likes per view %v, want a read 0 to stay 0", j.Value)
		}
		missing(t, all, p.ID, "7d", "comments_per_view")
		missing(t, all, p.ID, "7d", "saves_per_view")

		noViews := readAt(p, "7d", map[Metric]*float64{"views": nil, "follows_attributed": num(30)})
		missing(t, Judge([]Post{p}, noViews), p.ID, "7d", "follows_per_view")
		zeroViews := readAt(p, "7d", map[Metric]*float64{"views": num(0), "follows_attributed": num(30)})
		missing(t, Judge([]Post{p}, zeroViews), p.ID, "7d", "follows_per_view")
	})

	t.Run("per-view metrics get baselines", func(t *testing.T) {
		var posts []Post
		var obs []Observation
		for i := 1; i <= 5; i++ {
			p := post("h01", fmt.Sprintf("P%02d", i), TikTok, i)
			posts = append(posts, p)
			obs = append(obs, readAt(p, "7d", map[Metric]*float64{"views": num(1000), "follows_attributed": num(float64(10 * i))})...)
		}
		q := post("j01", "Q1", TikTok, 50)
		posts = append(posts, q)
		obs = append(obs, readAt(q, "7d", map[Metric]*float64{"views": num(1000), "follows_attributed": num(60)})...)
		j := judged(t, Judge(posts, obs), q.ID, "7d", "follows_per_view")
		if j.BaselinePosts != 5 || *j.Baseline != 3 || *j.Multiple != 2 {
			t.Fatalf("got %+v, want 6%% against a 3%% baseline from 5 Posts", j)
		}
	})
}

func TestBenchmarks(t *testing.T) {
	want := map[string]string{
		"comments per view": "Maria Wendt",
		"follows per view":  "Lana Kearney",
		"completion":        "Lana Kearney",
		"3-second hold":     "Lana Kearney",
		"For You share":     "Lana Kearney",
		"search share":      "Lana Kearney",
		"checkout views":    "Maria Wendt",
	}
	seen := map[string]bool{}
	for _, b := range Benchmarks() {
		if b.Unit == (Unit{}) || b.AsWritten == "" {
			t.Errorf("%s has no unit or wording: %+v", b.Name, b)
		}
		if b.Source != want[b.Name] {
			t.Errorf("%s from %q, want %q", b.Name, b.Source, want[b.Name])
		}
		if (b.Relation == "between") != (b.High != nil) {
			t.Errorf("%s: relation %s with high %v", b.Name, b.Relation, b.High)
		}
		seen[b.Name] = true
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("no benchmark %s", name)
		}
	}
}

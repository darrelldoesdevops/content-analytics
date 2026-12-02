package content

import (
	"fmt"
	"testing"
)

func typed(name string, typ PostType, day int) Post {
	p := post("", name, YouTube, day)
	p.Type = typ
	return p
}

func TestJudgeByPostType(t *testing.T) {
	var posts []Post
	var obs []Observation
	add := func(p Post, views float64) Post {
		posts = append(posts, p)
		obs = append(obs, readAt(p, "7d", map[Metric]*float64{"views": num(views)})...)
		return p
	}
	for i := 1; i <= 5; i++ {
		add(typed(fmt.Sprintf("L%d", i), Live, i), float64(i*100))
	}
	short := add(typed("S6", Short, 6), 3000)
	untyped := add(typed("U7", "", 7), 600)
	live := add(typed("L8", Live, 8), 900)
	all := Judge(posts, obs)

	t.Run("a Short among live Posts is compared only with Shorts", func(t *testing.T) {
		j := judged(t, all, short.ID, "7d", "views")
		if j.Type != Short || j.BaselinePosts != 0 || j.Baseline != nil || j.Multiple != nil {
			t.Fatalf("got %+v, want a short Baseline with no Posts: the five live Posts are not Shorts", j)
		}
	})

	t.Run("a live Post leaves out the Short and the untyped Post", func(t *testing.T) {
		j := judged(t, all, live.ID, "7d", "views")
		if j.Type != Live || j.BaselinePosts != 5 || *j.Baseline != 300 || *j.Multiple != 3 {
			t.Fatalf("got %+v, want 900 against the five live Posts' 300", j)
		}
	})

	t.Run("a Post with no type is compared with every Post on the Platform, as before", func(t *testing.T) {
		j := judged(t, all, untyped.ID, "7d", "views")
		if j.Type != "" || j.BaselinePosts != 6 || *j.Baseline != 350 {
			t.Fatalf("got %+v, want the median of all six earlier Posts (300 and 400 averaged)", j)
		}
	})

	t.Run("the 5-Post minimum applies per type", func(t *testing.T) {
		var shorts []Post
		var sobs []Observation
		for i := 1; i <= 4; i++ {
			p := typed(fmt.Sprintf("S%d", i), Short, i)
			shorts = append(shorts, p)
			sobs = append(sobs, readAt(p, "7d", map[Metric]*float64{"views": num(100)})...)
		}
		for i := 5; i <= 10; i++ {
			p := typed(fmt.Sprintf("L%d", i), Live, i)
			shorts = append(shorts, p)
			sobs = append(sobs, readAt(p, "7d", map[Metric]*float64{"views": num(100)})...)
		}
		q := typed("S11", Short, 11)
		shorts = append(shorts, q)
		sobs = append(sobs, readAt(q, "7d", map[Metric]*float64{"views": num(200)})...)
		if j := judged(t, Judge(shorts, sobs), q.ID, "7d", "views"); j.BaselinePosts != 4 || j.Multiple != nil {
			t.Fatalf("got %+v, want 4 Shorts and no Multiple though 10 Posts came before", j)
		}
	})
}

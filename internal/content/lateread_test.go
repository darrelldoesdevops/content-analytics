package content

import (
	"testing"
	"time"
)

func typedRead(post PostID, m Metric, v, ageHours float64) Number {
	n := poll(post, m, v, ageHours)
	n.Typed = true
	return n
}

func TestLateWindowIsAsLongAsTheSpan(t *testing.T) {
	for _, tc := range []struct {
		checkIn CheckIn
		limit   float64
		until   float64
	}{
		{CheckIns[0], 48, 72},
		{CheckIns[1], 9 * 24, 11 * 24},
		{CheckIns[2], 35 * 24, 42 * 24},
	} {
		s := tc.checkIn.SpanFrom(published)
		if !s.LateUntil.Equal(at(tc.until)) {
			t.Errorf("%s: LateUntil = %v, want %v", tc.checkIn.Name, s.LateUntil, at(tc.until))
		}
		if d := tc.checkIn.SpanDue(s.Due); d != s {
			t.Errorf("%s: SpanDue = %+v, want %+v", tc.checkIn.Name, d, s)
		}
		if s.CountsLate(s.Limit) || !s.CountsLate(s.Limit.Add(time.Nanosecond)) || !s.CountsLate(s.LateUntil) || s.CountsLate(s.LateUntil.Add(time.Nanosecond)) {
			t.Errorf("%s: the late window %v to %v does not start just after the limit and include its end", tc.checkIn.Name, s.Limit, s.LateUntil)
		}
		if s.CountsLate(s.Due) {
			t.Errorf("%s: a read inside the Span counts as late", tc.checkIn.Name)
		}
	}
}

func TestHoursPastLimitRoundUpToAWholeHour(t *testing.T) {
	s := CheckIns[1].SpanFrom(published)
	for _, tc := range []struct {
		past time.Duration
		want float64
	}{
		{time.Minute, 1},
		{30 * time.Hour, 30},
		{30*time.Hour + time.Second, 31},
		{48 * time.Hour, 48},
	} {
		if got := s.HoursPastLimit(s.Limit.Add(tc.past)); got == nil || *got != tc.want {
			t.Errorf("HoursPastLimit(limit + %v) = %v, want %v", tc.past, got, tc.want)
		}
	}
	for _, t0 := range []time.Time{s.Due, s.Limit, s.LateUntil.Add(time.Second)} {
		if got := s.HoursPastLimit(t0); got != nil {
			t.Errorf("HoursPastLimit(%v) = %v, want nil outside the late window", t0, *got)
		}
	}
	if got := LateMark(30); got != "late, 30h past limit" {
		t.Errorf("LateMark(30) = %q", got)
	}
}

func TestObserveLateRead(t *testing.T) {
	post := Post{ID: "t01-A1-tiktok", Platform: TikTok, Published: &published}

	t.Run("a typed manual read in the late window counts, marked with its hours past the limit", func(t *testing.T) {
		for _, tc := range []struct {
			checkIn  string
			age      float64
			pastHrs  float64
			readHere float64
		}{
			{"24h", 60, 12, 60},
			{"7d", 9*24 + 30, 30, 9*24 + 30},
			{"28d", 40 * 24, 120, 40 * 24},
		} {
			o := find(t, Observe(post, []Number{typedRead(post.ID, "views", 500, tc.age)}), tc.checkIn, "views")
			if o.Status != Read || o.Number == nil || o.Number.Value != 500 || o.PastLimitHours == nil || *o.PastLimitHours != tc.pastHrs {
				t.Errorf("%s views typed at %vh = %+v, want read and late %vh past limit", tc.checkIn, tc.age, o, tc.pastHrs)
			}
		}
	})

	t.Run("a read inside the Span carries no late mark", func(t *testing.T) {
		o := find(t, Observe(post, []Number{typedRead(post.ID, "views", 500, 40)}), "24h", "views")
		if o.Status != Read || o.PastLimitHours != nil {
			t.Fatalf("24h views typed at 40h = %+v, want read with no late mark", o)
		}
	})

	t.Run("a read inside the Span wins over an earlier-entered late read", func(t *testing.T) {
		inSpan := poll(post.ID, "views", 400, 47)
		inSpan.Source = API
		o := find(t, Observe(post, []Number{typedRead(post.ID, "views", 500, 50), inSpan}), "24h", "views")
		if o.Status != Read || o.Number.Value != 400 || o.PastLimitHours != nil {
			t.Fatalf("24h views = %+v, want the 47h read inside the Span", o)
		}
	})

	t.Run("the first late read wins over a later one", func(t *testing.T) {
		o := find(t, Observe(post, []Number{typedRead(post.ID, "views", 700, 70), typedRead(post.ID, "views", 600, 55)}), "24h", "views")
		if o.Status != Read || o.Number.Value != 600 || *o.PastLimitHours != 7 {
			t.Fatalf("24h views = %+v, want the 55h read, 7h past limit", o)
		}
	})

	t.Run("only typed manual reads count late", func(t *testing.T) {
		api := typedRead(post.ID, "views", 500, 60)
		api.Source = API
		studio := typedRead(post.ID, "views", 500, 60)
		studio.Source = StudioExport
		sheet := poll(post.ID, "views", 500, 60)
		for name, n := range map[string]Number{"an api read": api, "a studio export": studio, "a sheet read": sheet} {
			if o := find(t, Observe(post, []Number{n}), "24h", "views"); o.Status != NotYetRead || o.Number != nil || o.PastLimitHours != nil {
				t.Errorf("%s at 60h = %+v, want not_yet_read: only ca read's manual reads count late", name, o)
			}
		}
	})

	t.Run("a typed read past the late window stays outside the Check-in", func(t *testing.T) {
		o := find(t, Observe(post, []Number{typedRead(post.ID, "views", 500, 72+1.0/3600)}), "24h", "views")
		if o.Status != NotYetRead || o.Number != nil {
			t.Fatalf("24h views typed just past 72h = %+v, want not_yet_read", o)
		}
		if o := find(t, Observe(post, []Number{typedRead(post.ID, "views", 500, 72)}), "24h", "views"); o.Status != Read || *o.PastLimitHours != 24 {
			t.Fatalf("24h views typed at exactly 72h = %+v, want read, 24h past limit", o)
		}
	})

	t.Run("a late read is not looked for without a publish time", func(t *testing.T) {
		unknown := Post{ID: "t01-A2-tiktok", Platform: TikTok}
		if o := find(t, Observe(unknown, []Number{typedRead(unknown.ID, "views", 500, 60)}), "24h", "views"); o.Status != NotYetRead {
			t.Fatalf("got %+v, want not_yet_read", o)
		}
	})
}

func TestJudgeLeavesLateReadsOutOfOtherBaselines(t *testing.T) {
	posts, obs := history(6, func(i int) *float64 { return num(float64(i * 100)) })
	late := post("", "L1", TikTok, 3)
	posts = append(posts, late)
	lateObs := readAt(late, "7d", map[Metric]*float64{"views": num(90000), "saves": num(900), "likes": num(10)})
	for i := range lateObs {
		if lateObs[i].Metric != "likes" {
			lateObs[i].PastLimitHours = num(30)
		}
	}
	obs = append(obs, lateObs...)
	all := Judge(posts, obs)

	t.Run("a later Post's Baseline leaves the late read out", func(t *testing.T) {
		j := judged(t, all, "h01-P06-tiktok", "7d", "views")
		if j.BaselinePosts != 0 || j.Baseline != nil {
			t.Fatalf("P06 %+v, want no Baseline: its Batch is left out and L1 was read late", j)
		}
		if j.PastLimitHours != nil {
			t.Fatalf("P06 %+v carries a late mark it does not have", j)
		}
	})

	t.Run("the late read gets its own Multiple against the normal Baseline, marked late", func(t *testing.T) {
		j := judged(t, all, late.ID, "7d", "views")
		if j.BaselinePosts != 2 || *j.Baseline != 150 || j.PastLimitHours == nil || *j.PastLimitHours != 30 {
			t.Fatalf("L1 %+v, want P01 and P02 as its Baseline and late 30h past limit", j)
		}
	})

	t.Run("a number of the same Post read in time is not marked late", func(t *testing.T) {
		if j := judged(t, all, late.ID, "7d", "likes"); j.PastLimitHours != nil {
			t.Fatalf("L1 likes %+v carries a late mark", j)
		}
	})

	t.Run("a per-view rate built on a late read is late too", func(t *testing.T) {
		if j := judged(t, all, late.ID, "7d", "saves_per_view"); j.PastLimitHours == nil || *j.PastLimitHours != 30 {
			t.Fatalf("L1 saves_per_view %+v, want late 30h past limit", j)
		}
		if j := judged(t, all, late.ID, "7d", "likes_per_view"); j.PastLimitHours == nil || *j.PastLimitHours != 30 {
			t.Fatalf("L1 likes_per_view %+v, want late: its views were read late", j)
		}
	})
}

func TestLatestPastLimitTakesTheMostHours(t *testing.T) {
	for _, tc := range []struct {
		a, b *float64
		want *float64
	}{
		{nil, nil, nil},
		{num(3), nil, num(3)},
		{nil, num(4), num(4)},
		{num(3), num(9), num(9)},
		{num(9), num(3), num(9)},
	} {
		got := LatestPastLimit(tc.a, tc.b)
		if (got == nil) != (tc.want == nil) || (got != nil && *got != *tc.want) {
			t.Errorf("LatestPastLimit(%v, %v) = %v, want %v", tc.a, tc.b, got, tc.want)
		}
	}
}

package content

import (
	"testing"
	"time"
)

var published = time.Date(2026, 1, 5, 17, 0, 0, 0, Pacific)

func at(h float64) time.Time { return published.Add(time.Duration(h * float64(time.Hour))) }

func poll(post PostID, m Metric, v, ageHours float64) Number {
	return Number{Post: post, Metric: m, Value: v, Kind: Poll, Source: Manual, ReadAt: at(ageHours), AsOf: at(ageHours), RawPath: "raw/manual/x.json"}
}

func dailyShares(post PostID, v float64, through, readAt time.Time) Number {
	return Number{Post: post, Metric: "shares", Value: v, Kind: Daily, Source: API, ReadAt: readAt, AsOf: EndOfDay(through), RawPath: "raw/youtube/x.json"}
}

func find(t *testing.T, obs []Observation, checkIn string, m Metric) Observation {
	t.Helper()
	for _, o := range obs {
		if o.CheckIn.Name == checkIn && o.Metric == m {
			return o
		}
	}
	t.Fatalf("no observation %s %s", checkIn, m)
	return Observation{}
}

func TestObserve(t *testing.T) {
	t.Run("takes the first number at or after the check-in age", func(t *testing.T) {
		post := Post{ID: "t01-A1-tiktok", Platform: TikTok, Published: &published}
		obs := Observe(post, []Number{
			poll(post.ID, "views", 900, 23.5),
			poll(post.ID, "views", 1500, 30),
			poll(post.ID, "views", 1200, 26),
		})
		o := find(t, obs, "24h", "views")
		if o.Status != Read || o.Number.Value != 1200 {
			t.Fatalf("24h views = %+v, want the 26h read of 1200", o)
		}
		if got := o.Number.AsOf.Sub(published).Hours(); got != 26 {
			t.Fatalf("kept age %v, want the actual 26h", got)
		}
	})

	t.Run("uses a late read inside the limit", func(t *testing.T) {
		post := Post{ID: "t01-A1-youtube", Platform: YouTube, Published: &published}
		o := find(t, Observe(post, []Number{poll(post.ID, "views", 1800, 40)}), "24h", "views")
		if o.Status != Read || o.Number.Value != 1800 || o.Number.AsOf != at(40) {
			t.Fatalf("24h views = %+v, want the 40h read kept with its age", o)
		}
	})

	t.Run("leaves the check-in missing when the only read is past its limit", func(t *testing.T) {
		post := Post{ID: "t01-A1-youtube", Platform: YouTube, Published: &published}
		o := find(t, Observe(post, []Number{poll(post.ID, "views", 2200, 73)}), "24h", "views")
		if o.Status != NotYetRead || o.Number != nil {
			t.Fatalf("24h views = %+v, want not_yet_read: 73h is past the 48h limit", o)
		}
	})

	t.Run("counts a read exactly at the limit", func(t *testing.T) {
		post := Post{ID: "t01-A1-tiktok", Platform: TikTok, Published: &published}
		for _, c := range []struct {
			checkIn string
			limit   float64
		}{{"24h", 48}, {"7d", 216}, {"28d", 840}} {
			t.Run(c.checkIn, func(t *testing.T) {
				if o := find(t, Observe(post, []Number{poll(post.ID, "views", 10, c.limit)}), c.checkIn, "views"); o.Status != Read {
					t.Errorf("%s views read at %vh = %+v, want read", c.checkIn, c.limit, o)
				}
				justAfter := c.limit + 1.0/3600
				if o := find(t, Observe(post, []Number{poll(post.ID, "views", 10, justAfter)}), c.checkIn, "views"); o.Status != NotYetRead {
					t.Errorf("%s views read one second past %vh = %+v, want not_yet_read", c.checkIn, c.limit, o)
				}
			})
		}
	})

	t.Run("counts an in-limit daily bucket fetched past the limit", func(t *testing.T) {
		post := Post{ID: "t01-A1-youtube", Platform: YouTube, Published: &published}
		late := poll(post.ID, "shares", 9, 230)
		bucket := dailyShares(post.ID, 7, time.Date(2026, 1, 13, 0, 0, 0, 0, Pacific), time.Date(2026, 1, 16, 9, 0, 0, 0, Pacific))
		o := find(t, Observe(post, []Number{late, bucket}), "7d", "shares")
		if o.Status != Read || o.Number.Value != 7 || o.Number.AsOf.Sub(published).Hours() != 199 {
			t.Fatalf("7d shares = %+v, want the bucket through Jan 13 (199h), fetched at 256h after a late 230h poll", o)
		}
	})

	t.Run("caps a daily bucket by the end of its last day", func(t *testing.T) {
		post := Post{ID: "t01-A1-youtube", Platform: YouTube, Published: &published}
		bucket := dailyShares(post.ID, 7, time.Date(2026, 1, 14, 0, 0, 0, 0, Pacific), time.Date(2026, 1, 15, 9, 0, 0, 0, Pacific))
		if o := find(t, Observe(post, []Number{bucket}), "7d", "shares"); o.Status != NotYetRead || o.Number != nil {
			t.Fatalf("7d shares = %+v, want not_yet_read: a bucket through Jan 14 stands at 223h, past the 216h limit", o)
		}
	})

	t.Run("separates not yet read from not on platform", func(t *testing.T) {
		post := Post{ID: "t01-A1-instagram", Platform: Instagram, Published: &published}
		obs := Observe(post, nil)
		if o := find(t, obs, "7d", "likes"); o.Status != NotYetRead || o.Number != nil {
			t.Fatalf("instagram likes = %+v, want not_yet_read", o)
		}
		if o := find(t, obs, "7d", "completion_percent"); o.Status != NotOnPlatform {
			t.Fatalf("instagram completion = %+v, want not_on_platform", o)
		}
		if o := find(t, obs, "7d", "profile_visits_attributed"); o.Status != NotOnPlatform {
			t.Fatalf("instagram profile visits = %+v, want not_on_platform", o)
		}
	})

	t.Run("keeps a number the platform list does not expect", func(t *testing.T) {
		post := Post{ID: "t01-A1-instagram", Platform: Instagram, Published: &published}
		o := find(t, Observe(post, []Number{poll(post.ID, "completion_percent", 40, 170)}), "7d", "completion_percent")
		if o.Status != Read {
			t.Fatalf("got %+v, want the number kept as read", o)
		}
	})

	t.Run("judges only views at 24 hours", func(t *testing.T) {
		post := Post{ID: "t01-A1-tiktok", Platform: TikTok, Published: &published}
		for _, o := range Observe(post, nil) {
			if o.CheckIn.Name == "24h" && o.Metric != "views" {
				t.Fatalf("24h judges %s", o.Metric)
			}
		}
	})

	t.Run("places a daily bucket at the end of its day", func(t *testing.T) {
		post := Post{ID: "t01-A1-youtube", Platform: YouTube, Published: &published}
		day := time.Date(2026, 1, 12, 0, 0, 0, 0, Pacific)
		n := Number{Post: post.ID, Metric: "shares", Value: 7, Kind: Daily, Source: API,
			ReadAt: time.Date(2026, 1, 15, 9, 0, 0, 0, Pacific), AsOf: EndOfDay(day), RawPath: "raw/youtube/x.json"}
		o := find(t, Observe(post, []Number{n}), "7d", "shares")
		if o.Status != Read || o.Number.AsOf.Sub(published).Hours() != 175 {
			t.Fatalf("got %+v, want read with age 175h (midnight after Jan 12)", o)
		}
	})

	t.Run("falls back to the planned time", func(t *testing.T) {
		post := Post{ID: "t01-A1-tiktok", Platform: TikTok, Planned: &published}
		o := find(t, Observe(post, []Number{poll(post.ID, "views", 10, 25)}), "24h", "views")
		if o.Status != Read || !o.Due.Equal(at(24)) {
			t.Fatalf("got %+v, want due 24h after the planned time", o)
		}
		if _, basis := post.AgeOrigin(); basis != FromPlanned {
			t.Fatalf("basis %s", basis)
		}
	})

	t.Run("reads nothing without any publish time", func(t *testing.T) {
		post := Post{ID: "t01-A1-tiktok", Platform: TikTok}
		o := find(t, Observe(post, []Number{poll(post.ID, "views", 10, 25)}), "24h", "views")
		if o.Status != NotYetRead || o.Due != nil {
			t.Fatalf("got %+v, want not_yet_read with no due time", o)
		}
	})
}

func TestNumbersGet(t *testing.T) {
	var n Numbers
	n.Set("follows_attributed", 0)

	t.Run("a read zero stays zero", func(t *testing.T) {
		if v, ok := n.Get("follows_attributed"); !ok || v != 0 {
			t.Fatalf("a read zero must stay a read zero, got %v %v", v, ok)
		}
	})

	t.Run("an unread number is missing", func(t *testing.T) {
		if _, ok := n.Get("views"); ok {
			t.Fatal("views was never read but Get reports it")
		}
	})
}

func TestMetrics(t *testing.T) {
	for _, m := range Metrics() {
		t.Run(string(m.Name), func(t *testing.T) {
			if len(m.On) == 0 || m.Unit == "" || m.Meaning == "" {
				t.Errorf("metric %s is incomplete: %+v", m.Name, m)
			}
		})
	}
}

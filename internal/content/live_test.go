package content

import "testing"

func TestLiveOnlyMetrics(t *testing.T) {
	live := []Metric{"peak_concurrent_viewers", "average_concurrent_viewers"}
	for _, tc := range []struct {
		name string
		post Post
		want Status
	}{
		{"a live Post has them", Post{ID: "a-youtube", Platform: YouTube, Type: Live, Published: &published}, NotYetRead},
		{"a Post of unknown type may have them", Post{ID: "b-youtube", Platform: YouTube, Published: &published}, NotYetRead},
		{"a Short has none", Post{ID: "c-youtube", Platform: YouTube, Type: Short, Published: &published}, NotOnPlatform},
		{"a long-form video has none", Post{ID: "d-youtube", Platform: YouTube, Type: LongForm, Published: &published}, NotOnPlatform},
		{"TikTok has none", Post{ID: "e-tiktok", Platform: TikTok, Type: Live, Published: &published}, NotOnPlatform},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := Observe(tc.post, nil)
			for _, m := range live {
				if o := find(t, obs, "7d", m); o.Status != tc.want || o.Number != nil {
					t.Errorf("7d %s = %+v, want %s", m, o, tc.want)
				}
			}
		})
	}

	t.Run("a number read for a live Post is observed", func(t *testing.T) {
		post := Post{ID: "a-youtube", Platform: YouTube, Type: Live, Published: &published}
		n := Number{Post: post.ID, Metric: "peak_concurrent_viewers", Value: 41, Kind: Daily, Source: API, ReadAt: at(200), AsOf: at(180)}
		if o := find(t, Observe(post, []Number{n}), "7d", "peak_concurrent_viewers"); o.Status != Read || o.Number.Value != 41 {
			t.Fatalf("7d peak = %+v, want 41", o)
		}
	})

	t.Run("the catalog names the type", func(t *testing.T) {
		for _, m := range Metrics() {
			want := []PostType(nil)
			if m.Name == live[0] || m.Name == live[1] {
				want = []PostType{Live}
			}
			if len(m.Types) != len(want) || (len(want) == 1 && m.Types[0] != want[0]) {
				t.Errorf("%s types %v, want %v", m.Name, m.Types, want)
			}
		}
	})
}

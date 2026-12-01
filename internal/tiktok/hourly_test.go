package tiktok

import (
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func hoursFrom(first time.Time, values ...float64) []hourViews {
	out := make([]hourViews, len(values))
	for i := range values {
		start := float64(first.Add(time.Duration(i) * time.Hour).Unix())
		out[i] = hourViews{Start: flex{v: &start}, Views: flex{v: &values[i]}}
	}
	return out
}

func ones(n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = 1
	}
	return out
}

func TestViewsAt24h(t *testing.T) {
	onHour := time.Date(2026, 1, 12, 17, 0, 0, 0, content.Pacific)
	midHour := onHour.Add(20 * time.Minute)
	later := onHour.Add(72 * time.Hour)

	for _, c := range []struct {
		name      string
		published time.Time
		hours     []hourViews
		want      float64
		asOf      time.Time
		ok        bool
	}{
		{"a Post published on the hour sums its first 24 hours", onHour, hoursFrom(onHour, ones(30)...), 24, onHour.Add(24 * time.Hour), true},
		{"a Post published mid-hour sums through the hour holding its 24-hour mark", midHour, hoursFrom(onHour, ones(30)...), 25, onHour.Add(25 * time.Hour), true},
		{"hours before publishing are left out", onHour, hoursFrom(onHour.Add(-3*time.Hour), ones(30)...), 24, onHour.Add(24 * time.Hour), true},
		{"fewer than 24 hours leaves it missing", onHour, hoursFrom(onHour, ones(23)...), 0, time.Time{}, false},
		{"a missing hour leaves it missing", onHour, append(hoursFrom(onHour, ones(5)...), hoursFrom(onHour.Add(6*time.Hour), ones(24)...)...), 0, time.Time{}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, asOf, ok := viewsAt24h(c.published, later, c.hours)
			if ok != c.ok || got != c.want || !asOf.Equal(c.asOf) {
				t.Fatalf("viewsAt24h = %v as of %v, %v; want %v as of %v, %v", got, asOf, ok, c.want, c.asOf, c.ok)
			}
		})
	}

	t.Run("an hour listed twice or with no value inside the first 24 leaves it missing", func(t *testing.T) {
		h := hoursFrom(onHour, ones(25)...)
		if _, _, ok := viewsAt24h(onHour, later, append(h, h[3])); ok {
			t.Fatal("an hour listed twice was summed")
		}
		h = hoursFrom(onHour, ones(25)...)
		h[5].Views = flex{}
		if _, _, ok := viewsAt24h(onHour, later, h); ok {
			t.Fatal("an hour with no value was summed")
		}
	})

	t.Run("an hour still running at the read is not counted", func(t *testing.T) {
		h := hoursFrom(onHour, ones(30)...)
		if _, _, ok := viewsAt24h(midHour, onHour.Add(24*time.Hour+30*time.Minute), h); ok {
			t.Fatal("the hour holding the 24-hour mark was summed before it ended")
		}
		if got, asOf, ok := viewsAt24h(midHour, onHour.Add(25*time.Hour), h); !ok || got != 25 || !asOf.Equal(onHour.Add(25*time.Hour)) {
			t.Fatalf("viewsAt24h at the hour's end = %v as of %v, %v", got, asOf, ok)
		}
	})

	t.Run("a broken hour after the 24-hour mark does not matter", func(t *testing.T) {
		h := hoursFrom(onHour, ones(30)...)
		h[27].Views = flex{}
		if got, _, ok := viewsAt24h(onHour, later, h); !ok || got != 24 {
			t.Fatalf("viewsAt24h = %v, %v", got, ok)
		}
	})
}

package checkout_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/checkout"
	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/fake"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func vercel(t *testing.T, fixture string) *fake.Vercel {
	t.Helper()
	v, err := fake.NewVercel("../../testdata/checkout/" + fixture)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(v.Close)
	return v
}

func collector(v *fake.Vercel, known ...string) *checkout.Collector {
	days := map[string]bool{}
	for _, d := range known {
		days[d] = true
	}
	return &checkout.Collector{
		API:         v.URL,
		Credentials: func() (checkout.Credentials, error) { return checkout.FromEnv(v.Env) },
		Known:       func() (map[string]bool, error) { return days, nil },
		Client:      http.DefaultClient,
	}
}

func pacific(day string, hour int) time.Time {
	d, _ := time.ParseInLocation(time.DateOnly, day, content.Pacific)
	return d.Add(time.Duration(hour) * time.Hour)
}

func asked(v *fake.Vercel) []string {
	var out []string
	for _, q := range v.Asked() {
		if q.Since.Equal(content.CheckoutFrom) && q.Until.Sub(q.Since) > 24*time.Hour {
			out = append(out, q.Endpoint+" since")
			continue
		}
		out = append(out, q.Endpoint+" "+q.Since.Format(time.DateOnly))
	}
	return out
}

func parsed(t *testing.T, r pass.Response) map[string]raw.Visits {
	t.Helper()
	c, err := raw.Parse(checkout.Source, r.Body, "raw/checkout/x/visits.json")
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]raw.Visits{}
	for _, v := range c.Visits {
		key := v.Day()
		if v.Span == raw.SinceSpan {
			key = "since"
		}
		out[key] = v
	}
	return out
}

func TestCollector(t *testing.T) {
	nov27 := pacific("2026-11-27", 9)

	t.Run("asks for each whole day since November 23 and for the range to now", func(t *testing.T) {
		v := vercel(t, "vercel")
		r, err := collector(v).List(nov27)
		if err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(asked(v), " "); got != "aggregate 2026-11-23 aggregate 2026-11-24 aggregate 2026-11-25 aggregate 2026-11-26 count since" {
			t.Fatalf("asked for %s", got)
		}
		got := parsed(t, r)
		if d := got["2026-11-23"]; d.Visitors == nil || *d.Visitors != 31 || *d.Pageviews != 40 || !d.ReadAt.Equal(nov27) || d.VercelSince != "2026-11-23T08:00:00.000Z" {
			t.Errorf("November 23: %+v", d)
		}
		if d := got["2026-11-25"]; d.Visitors == nil || *d.Visitors != 0 || *d.Pageviews != 0 {
			t.Errorf("a day Vercel has no rows for is a read of 0: %+v", d)
		}
		if s := got["since"]; s.Endpoint != raw.Count || s.Visitors == nil || *s.Visitors != 83 || *s.Pageviews != 103 || !s.Until.Equal(nov27) {
			t.Errorf("since November 23: %+v", s)
		}
		if r.Name != "visits.json" || !strings.Contains(string(r.Body), `"data":[{"requestPath":"/","pageviews":40,"visitors":31}]`) {
			t.Errorf("the archive must keep each Vercel response as it arrived:\n%s", r.Body)
		}
	})

	t.Run("skips the days it already has", func(t *testing.T) {
		v := vercel(t, "vercel")
		if _, err := collector(v, "2026-11-23", "2026-11-24").List(nov27); err != nil {
			t.Fatal(err)
		}
		if got := strings.Join(asked(v), " "); got != "aggregate 2026-11-25 aggregate 2026-11-26 count since" {
			t.Fatalf("asked for %s", got)
		}
	})

	t.Run("reads a day older than the reach from visits/count and newer ones from visits/aggregate", func(t *testing.T) {
		v := vercel(t, "vercel")
		r, err := collector(v, "2026-11-23", "2026-11-24", "2026-11-26", "2026-11-27", "2026-11-28").List(pacific("2026-12-26", 9))
		if err != nil {
			t.Fatal(err)
		}
		got := asked(v)
		if len(got) != 29 || got[0] != "count 2026-11-25" || got[1] != "aggregate 2026-11-29" || got[27] != "aggregate 2026-12-25" || got[28] != "count since" {
			t.Fatalf("asked for %v", got)
		}
		if d := parsed(t, r)["2026-12-25"]; d.Visitors == nil || *d.Visitors != 5 {
			t.Errorf("December 25: %+v", d)
		}
	})

	t.Run("an old day Vercel refuses stays missing with the reason", func(t *testing.T) {
		v := vercel(t, "vercel")
		r, err := collector(v, "2026-11-23", "2026-11-24", "2026-11-25", "2026-11-26", "2026-11-27").List(pacific("2026-12-27", 9))
		if err != nil {
			t.Fatal(err)
		}
		d := parsed(t, r)["2026-11-28"]
		if d.Visitors != nil || d.Pageviews != nil || !strings.Contains(d.Reason, "402 payment_required") {
			t.Fatalf("November 28: %+v", d)
		}
	})

	t.Run("a busy Vercel skips checkout until the next slot", func(t *testing.T) {
		v := vercel(t, "busy")
		r, err := collector(v).List(nov27)
		var skip *pass.SkipError
		if !errors.As(err, &skip) || !strings.Contains(skip.Reason, "503") || !strings.Contains(skip.Reason, "next slot") || len(r.Body) != 0 {
			t.Fatalf("want a skip for the 503, got %v", err)
		}
	})

	t.Run("with nothing to ask it archives nothing", func(t *testing.T) {
		v := vercel(t, "vercel")
		r, err := collector(v).List(pacific("2026-11-22", 9))
		if err != nil || len(r.Body) != 0 || len(v.Asked()) != 0 {
			t.Fatalf("before November 23: %v, %d bytes, asked %v", err, len(r.Body), asked(v))
		}
	})

	t.Run("a missing key skips checkout and says which", func(t *testing.T) {
		v := vercel(t, "no-key")
		_, err := collector(v).List(nov27)
		var skip *pass.SkipError
		if !errors.As(err, &skip) || !strings.Contains(skip.Reason, "VERCEL_TOKEN") || len(v.Asked()) != 0 {
			t.Fatalf("want a skip naming VERCEL_TOKEN before asking Vercel, got %v (asked %v)", err, asked(v))
		}
	})

	t.Run("a rejected key skips checkout without showing the key", func(t *testing.T) {
		v := vercel(t, "rejected")
		r, err := collector(v).List(nov27)
		var skip *pass.SkipError
		if !errors.As(err, &skip) || !strings.Contains(skip.Reason, "403") || len(r.Body) != 0 {
			t.Fatalf("want a skip for the 403, got %v and %d bytes", err, len(r.Body))
		}
		if strings.Contains(skip.Reason, v.Env["VERCEL_TOKEN"]) {
			t.Fatal("the skip reason holds the key")
		}
	})

	t.Run("the archived response never holds the key", func(t *testing.T) {
		v := vercel(t, "vercel")
		r, err := collector(v).List(nov27)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(r.Body), v.Env["VERCEL_TOKEN"]) {
			t.Fatal("the archived response holds the key")
		}
	})
}

func TestParse(t *testing.T) {
	for _, c := range []struct{ name, body string }{
		{"two rows for the checkout page", `{"at":"2026-11-27T09:00:00-08:00","queries":[{"span":"day","endpoint":"aggregate","since":"2026-11-23T00:00:00-08:00","until":"2026-11-23T23:59:59.999-08:00","response":{"data":[{"requestPath":"/","visitors":1,"pageviews":1},{"requestPath":"/","visitors":2,"pageviews":2}]}}]}`},
		{"a negative count", `{"at":"2026-11-27T09:00:00-08:00","queries":[{"span":"day","endpoint":"aggregate","since":"2026-11-23T00:00:00-08:00","until":"2026-11-23T23:59:59.999-08:00","response":{"data":[{"requestPath":"/","visitors":-1,"pageviews":1}]}}]}`},
		{"a day that is not whole", `{"at":"2026-11-27T09:00:00-08:00","queries":[{"span":"day","endpoint":"aggregate","since":"2026-11-23T06:00:00-08:00","until":"2026-11-23T23:59:59.999-08:00","response":{"data":[{"requestPath":"/","visitors":1,"pageviews":1}]}}]}`},
		{"an unknown field", `{"at":"2026-11-27T09:00:00-08:00","token":"x","queries":[]}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, err := raw.Parse(checkout.Source, []byte(c.body), "raw/checkout/x/visits.json"); err == nil {
				t.Fatal("accepted")
			}
		})
	}

	t.Run("an answer with no data list holds no read", func(t *testing.T) {
		got, err := raw.Parse(checkout.Source, []byte(`{"at":"2026-11-27T09:00:00-08:00","queries":[{"span":"day","endpoint":"aggregate","since":"2026-11-23T00:00:00-08:00","until":"2026-11-23T23:59:59.999-08:00","response":{"version":1}}]}`), "raw/checkout/x/visits.json")
		if err != nil || len(got.Visits) != 0 {
			t.Fatalf("%+v (%v)", got.Visits, err)
		}
	})

	t.Run("a null count stays missing", func(t *testing.T) {
		got, err := raw.Parse(checkout.Source, []byte(`{"at":"2026-11-27T09:00:00-08:00","queries":[{"span":"day","endpoint":"aggregate","since":"2026-11-23T00:00:00-08:00","until":"2026-11-23T23:59:59.999-08:00","response":{"data":[{"requestPath":"/","visitors":null,"pageviews":4}]}}]}`), "raw/checkout/x/visits.json")
		if err != nil || len(got.Visits) != 1 || got.Visits[0].Visitors != nil || *got.Visits[0].Pageviews != 4 {
			t.Fatalf("%+v (%v)", got.Visits, err)
		}
	})
}

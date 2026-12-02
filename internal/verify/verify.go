// Package verify holds the pieces of ca that exist only to drive it against
// testdata/: the --fake, --checkout-fake, --youtube, --instagram-fake and --tiktok-fake collector flags for ca pass and the
// CA_NOW clock. Only the verification build (go build -tags verify ./cmd/ca)
// and tests link it; the ca that runs on Darrell's Mac has none of them.
package verify

import (
	"flag"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/checkout"
	"github.com/darrelldoesdevops/content-analytics/internal/fake"
	"github.com/darrelldoesdevops/content-analytics/internal/fake/instagramapi"
	"github.com/darrelldoesdevops/content-analytics/internal/fakeyoutube"
	"github.com/darrelldoesdevops/content-analytics/internal/instagram"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/tiktok"
	"github.com/darrelldoesdevops/content-analytics/internal/tiktok/studiofake"
	"github.com/darrelldoesdevops/content-analytics/internal/youtube"
)

// Usage is what the verification build adds to ca's usage text.
const Usage = `
verification build only (go build -tags verify ./cmd/ca):
  ca pass --fake DIR adds the made-up collector over DIR, for example testdata/pass/fake
  ca pass --checkout-fake DIR adds the checkout collector over a made-up Vercel, for example testdata/checkout/vercel
  ca pass --youtube DIR adds the YouTube collector against a made-up Google over DIR, for example testdata/pass/youtube
  ca pass --instagram-fake DIR points the Instagram collector at a made-up Instagram API over DIR, for example testdata/instagram/api
  ca pass --tiktok-fake DIR adds the TikTok collectors over a made-up Studio in DIR, for example testdata/tiktok/studio
  CA_NOW=TIME fixes the clock, RFC 3339 or "YYYY-MM-DD HH:MM" Pacific`

// FakeFlag adds --fake DIR to ca pass's flags and returns the collectors it
// names once the flags are parsed.
func FakeFlag(fs *flag.FlagSet) func() ([]pass.Collector, error) {
	dir := fs.String("fake", "", "add the made-up collector over this fixture folder, for example testdata/pass/fake")
	return func() ([]pass.Collector, error) {
		if *dir == "" {
			return nil, nil
		}
		c, err := fake.New(*dir)
		if err != nil {
			return nil, err
		}
		return []pass.Collector{c}, nil
	}
}

// CheckoutFlag adds --checkout-fake DIR to ca pass's flags. With it, the
// checkout collector asks a made-up Vercel over DIR, for example
// testdata/checkout/vercel, with that fixture's made-up .env lines; without
// it the verification build has no checkout collector and never reads .env.
func CheckoutFlag(fs *flag.FlagSet) func() ([]pass.Collector, error) {
	dir := fs.String("checkout-fake", "", "add the checkout collector over a made-up Vercel in this fixture folder, for example testdata/checkout/vercel")
	return func() ([]pass.Collector, error) {
		if *dir == "" {
			return nil, nil
		}
		v, err := fake.NewVercel(*dir)
		if err != nil {
			return nil, err
		}
		data := fs.Lookup("data").Value.String()
		return []pass.Collector{&checkout.Collector{
			API:         v.URL,
			Credentials: func() (checkout.Credentials, error) { return checkout.FromEnv(v.Env) },
			Known:       func() (map[string]bool, error) { return checkout.KnownIn(data) },
			Client:      http.DefaultClient,
		}}, nil
	}
}

// YouTubeFlag adds --youtube DIR to ca pass's flags: the real YouTube
// collector, signed in with made-up credentials in a new temp folder and
// pointed at a made-up Google serving the fixtures in DIR as of CA_NOW.
func YouTubeFlag(parse func(string) (time.Time, error)) func(fs *flag.FlagSet) func() ([]pass.Collector, error) {
	return func(fs *flag.FlagSet) func() ([]pass.Collector, error) {
		dir := fs.String("youtube", "", "add the YouTube collector against a made-up Google over this fixture folder, for example testdata/pass/youtube")
		return func() ([]pass.Collector, error) {
			if *dir == "" {
				return nil, nil
			}
			if _, err := os.Stat(*dir); err != nil {
				return nil, err
			}
			now, err := Clock(os.Getenv("CA_NOW"), parse)
			if err != nil {
				return nil, err
			}
			root, err := os.MkdirTemp("", "ca-verify-youtube-")
			if err != nil {
				return nil, err
			}
			if err := fakeyoutube.WriteCredentials(root); err != nil {
				return nil, err
			}
			server := fakeyoutube.Start(*dir, now)
			c, err := youtube.New(root)
			if err != nil {
				return nil, err
			}
			c.TokenURL, c.DataURL, c.AnalyticsURL = server.TokenURL(), server.DataURL(), server.AnalyticsURL()
			c.Typed = youtube.TypedIn(fs.Lookup("data").Value.String())
			return []pass.Collector{c}, nil
		}
	}
}

// InstagramFlag adds --instagram-fake DIR to ca pass's flags and returns the
// Instagram API the collector calls once the flags are parsed: a made-up one
// over DIR, or graph.facebook.com when DIR is empty. The collector still
// needs a token file beside the data folder.
func InstagramFlag(fs *flag.FlagSet) func() (string, error) {
	dir := fs.String("instagram-fake", "", "point the Instagram collector at a made-up Instagram API over this fixture folder, for example testdata/instagram/api")
	return func() (string, error) {
		if *dir == "" {
			return instagram.GraphURL, nil
		}
		s, err := instagramapi.Start(*dir)
		if err != nil {
			return "", err
		}
		return s.URL, nil
	}
}

// Clock is the clock CA_NOW names, or time.Now when it is empty.
func Clock(caNow string, parse func(string) (time.Time, error)) (func() time.Time, error) {
	if caNow == "" {
		return time.Now, nil
	}
	t, err := parse(caNow)
	if err != nil {
		return nil, fmt.Errorf("CA_NOW: %w", err)
	}
	return func() time.Time { return t }, nil
}

// TikTokFakeFlag adds --tiktok-fake DIR to ca pass's flags: the TikTok
// collectors, reaching a made-up Studio over DIR served on a local port until
// ca exits.
func TikTokFakeFlag(fs *flag.FlagSet) func() ([]pass.Collector, error) {
	dir := fs.String("tiktok-fake", "", "add the TikTok collectors over a made-up Studio in this fixture folder, for example testdata/tiktok/studio")
	return func() ([]pass.Collector, error) {
		if *dir == "" {
			return nil, nil
		}
		s, err := studiofake.Start(*dir)
		if err != nil {
			return nil, err
		}
		data := "data"
		if f := fs.Lookup("data"); f != nil {
			data = f.Value.String()
		}
		return []pass.Collector{tiktok.New(s.Browser, s.URL, s.Handle), tiktok.NewExport(s.Browser, s.URL, data)}, nil
	}
}

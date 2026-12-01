// Package verify holds the pieces of ca that exist only to drive it against
// testdata/: the --fake collector flag for ca pass and the CA_NOW clock.
// Only the verification build (go build -tags verify ./cmd/ca) and tests link
// it; the ca that runs on Darrell's Mac has neither.
package verify

import (
	"flag"
	"fmt"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/fake"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
)

// Usage is what the verification build adds to ca's usage text.
const Usage = `
verification build only (go build -tags verify ./cmd/ca):
  ca pass --fake DIR adds the made-up collector over DIR, for example testdata/pass/fake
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

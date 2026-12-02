package main

import (
	"flag"
	"path/filepath"

	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/youtube"
)

func init() { passFlags = append(passFlags, youtubeBesideData) }

func youtubeBesideData(fs *flag.FlagSet) func() ([]pass.Collector, error) {
	return func() ([]pass.Collector, error) {
		data := filepath.Clean(fs.Lookup("data").Value.String())
		c, err := youtube.New(filepath.Dir(data))
		if c == nil || err != nil {
			return nil, err
		}
		c.Typed = youtube.TypedIn(data)
		c.KeptReach = youtube.KeptReachIn(data)
		return []pass.Collector{c}, nil
	}
}

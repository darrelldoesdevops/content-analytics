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
		root := filepath.Dir(filepath.Clean(fs.Lookup("data").Value.String()))
		c, err := youtube.New(root)
		if c == nil || err != nil {
			return nil, err
		}
		return []pass.Collector{c}, nil
	}
}

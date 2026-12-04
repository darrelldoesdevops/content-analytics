package main

import (
	"flag"
	"net/http"
	"path/filepath"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/instagram"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
)

func init() { passFlags = append(passFlags, instagramCollector) }

var instagramAPI = func(*flag.FlagSet) func() (string, error) {
	return func() (string, error) { return instagram.GraphURL, nil }
}

func instagramCollector(fs *flag.FlagSet) func() ([]pass.Collector, error) {
	api := instagramAPI(fs)
	return func() ([]pass.Collector, error) {
		token := filepath.Join(credentialDir(fs), instagram.TokenFile)
		if ok, err := instagram.HasToken(token); !ok || err != nil {
			return nil, err
		}
		url, err := api()
		if err != nil {
			return nil, err
		}
		return []pass.Collector{instagram.New(url, token, &http.Client{Timeout: time.Minute})}, nil
	}
}

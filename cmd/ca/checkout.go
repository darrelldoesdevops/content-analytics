package main

import (
	"errors"
	"flag"
	"os"

	"github.com/darrelldoesdevops/content-analytics/internal/checkout"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
)

func init() {
	passFlags = append(passFlags, func(fs *flag.FlagSet) func() ([]pass.Collector, error) { return checkoutFlag(fs) })
}

var checkoutFlag = vercelCheckout

func vercelCheckout(fs *flag.FlagSet) func() ([]pass.Collector, error) {
	return func() ([]pass.Collector, error) {
		if _, err := os.Stat(checkout.EnvFile); errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return []pass.Collector{checkout.New(checkout.EnvFile, fs.Lookup("data").Value.String())}, nil
	}
}

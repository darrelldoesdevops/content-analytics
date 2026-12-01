package main

import (
	"flag"

	"github.com/darrelldoesdevops/content-analytics/internal/checkout"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
)

func init() {
	passFlags = append(passFlags, func(fs *flag.FlagSet) func() ([]pass.Collector, error) { return checkoutFlag(fs) })
}

var checkoutFlag = vercelCheckout

func vercelCheckout(fs *flag.FlagSet) func() ([]pass.Collector, error) {
	return func() ([]pass.Collector, error) {
		return []pass.Collector{checkout.New(checkout.EnvFile, fs.Lookup("data").Value.String())}, nil
	}
}

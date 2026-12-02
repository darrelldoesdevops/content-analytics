//go:build verify

package main

import (
	"os"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/fake"
	"github.com/darrelldoesdevops/content-analytics/internal/verify"
)

func init() {
	fake.ServeVercelCLI()
	usageTail = verify.Usage
	usage = usageText()
	passFlags = append(passFlags, verify.FakeFlag, verify.YouTubeFlag(parseTime))
	checkoutFlag = verify.CheckoutFlag
	instagramAPI = verify.InstagramFlag
	startClock = func() (func() time.Time, error) { return verify.Clock(os.Getenv("CA_NOW"), parseTime) }
}

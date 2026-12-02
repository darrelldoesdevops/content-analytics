package main

import (
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/fake"
	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

func TestMain(m *testing.M) {
	fake.ServeVercelCLI()
	testexec.Main(m)
}

func TestVerificationBuildChecksOut(t *testing.T) {
	if testing.Short() {
		t.Skip("builds ca")
	}
	bin := buildCa(t, "verify")
	out, err := caBinary(t, bin, "2026-11-27 09:00", "pass", "--checkout-fake", checkoutFake+"vercel", "--no-push", "--data", t.TempDir())
	if err != nil || !strings.Contains(out, "checkout: listed 0 Posts; 0 Check-ins due; 5 Raw reads; 1 archived responses") {
		t.Fatalf("the verification build's made-up Vercel CLI (%v):\n%s", err, out)
	}
}

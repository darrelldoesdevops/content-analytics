package checkout_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/checkout"
)

func executable(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "vercel")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestFindCLI(t *testing.T) {
	onPath := executable(t, t.TempDir())
	homebrew := executable(t, t.TempDir())
	configured := executable(t, t.TempDir())
	none := filepath.Join(t.TempDir(), "vercel")
	t.Setenv("PATH", filepath.Dir(onPath))

	for _, c := range []struct {
		name, configured, homebrew, want string
	}{
		{"VERCEL_CLI in .env comes first", configured, homebrew, configured},
		{"then Homebrew's, since the LaunchAgent's PATH is minimal", "", homebrew, homebrew},
		{"then PATH", "", none, onPath},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := checkout.FindCLIAt(c.configured, c.homebrew)
			if err != nil || got != c.want {
				t.Fatalf("got %q, %v; want %q", got, err, c.want)
			}
		})
	}

	t.Run("a VERCEL_CLI that is not there is not replaced by another", func(t *testing.T) {
		_, err := checkout.FindCLIAt(none, homebrew)
		if err == nil || !strings.Contains(err.Error(), "the VERCEL_CLI in .env") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("no CLI anywhere says to install it and sign in", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		_, err := checkout.FindCLIAt("", none)
		if err == nil || err.Error() != "no Vercel CLI at "+none+" or on PATH; install it, then run `vercel login`" {
			t.Fatalf("err = %v", err)
		}
	})
}

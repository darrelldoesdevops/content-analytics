package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func buildCa(t *testing.T, tags ...string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "ca")
	args := []string{"build", "-o", bin}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	if out, err := exec.Command("go", append(args, ".")...).CombinedOutput(); err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return bin
}

func caBinary(t *testing.T, bin, caNow string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "CA_NOW="+caNow)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestBuilds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds ca twice")
	}

	t.Run("the ca Darrell runs has no fake collector and ignores CA_NOW", func(t *testing.T) {
		bin := buildCa(t)
		b, err := os.ReadFile(bin)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range []string{"CA_NOW", "internal/fake", "internal/verify", "studiofake", "tiktok-fake"} {
			if bytes.Contains(b, []byte(s)) {
				t.Errorf("the default build contains %q", s)
			}
		}
		data := t.TempDir()
		if out, err := caBinary(t, bin, "2026-01-13 18:00", "pass", "--fake", fakeDir, "--data", data); err == nil || !strings.Contains(out, "flag provided but not defined: -fake") {
			t.Fatalf("--fake was accepted: %v\n%s", err, out)
		}
		for _, args := range [][]string{{"-h"}, {"pass", "-h"}, {"read", "-h"}} {
			if out, err := caBinary(t, bin, "", args...); err != nil || !strings.Contains(out, "usage:") {
				t.Errorf("ca %s: want usage and exit 0, got %v\n%s", strings.Join(args, " "), err, out)
			}
		}
		out, err := caBinary(t, bin, "2026-01-13 18:00", "pass", "--data", data)
		today := time.Now().In(content.Pacific).Format(time.DateOnly)
		if err != nil || !strings.Contains(out, "for "+today) || strings.Contains(out, "2026-01-13") {
			t.Fatalf("CA_NOW changed the clock, or the pass failed (%v):\n%s", err, out)
		}
	})

	t.Run("the verification build has both", func(t *testing.T) {
		bin := buildCa(t, "verify")
		data := t.TempDir()
		out, err := caBinary(t, bin, "2026-01-13 18:00", "pass", "--fake", fakeDir, "--data", data)
		if err != nil || !strings.Contains(out, "fake: listed 6 Posts") || !strings.Contains(out, "recorded the run in run_records for 2026-01-13") {
			t.Fatalf("verification build pass (%v):\n%s", err, out)
		}
	})
}

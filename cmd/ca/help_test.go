package main

import (
	"errors"
	"flag"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"-h"}, {"--help"}, {"help"}} {
		out, err := ca(t, time.Now(), args...)
		if err != nil || !strings.HasPrefix(out, "usage:") {
			t.Errorf("ca %s: want usage and no error, got %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	for _, args := range [][]string{
		{"pass", "-h"}, {"read", "-h"}, {"import-sheet", "--help"}, {"register", "-h"},
		{"recompute", "-h"}, {"restore", "-h"}, {"rebuild", "-h"}, {"show", "-h"},
	} {
		if _, err := ca(t, time.Now(), args...); !errors.Is(err, flag.ErrHelp) || !strings.Contains(err.Error(), "usage:") {
			t.Errorf("ca %s: want a help request carrying the usage, got %v", strings.Join(args, " "), err)
		}
	}
}

func TestUsageLines(t *testing.T) {
	for _, start := range []string{"pass:", "link gives", "due --browser", "serve answers", "launchd/install.sh"} {
		var found []string
		for _, line := range strings.Split(usage, "\n") {
			if strings.Contains(line, start) && !strings.HasPrefix(line, "  ca ") {
				found = append(found, line)
			}
		}
		if len(found) != 1 || !strings.HasPrefix(found[0], start) {
			t.Errorf("want one usage line starting %q, got %q", start, found)
		}
	}
}

func TestSameInstant(t *testing.T) {
	t.Run("a read that replaces one entered in the same instant gets its own name", func(t *testing.T) {
		data := t.TempDir()
		day := time.Date(2026, 1, 7, 18, 0, 0, 0, content.Pacific)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "read", "t01-A2", "youtube", "--views", "6400", "--at", "2026-01-07 17:30", "--data", data)
		typo := strings.Fields(strings.TrimPrefix(lineWith(t, out, "wrote"), "wrote "))[0]
		out = mustCa(t, day, "read", "t01-A2", "youtube", "--views", "640", "--at", "2026-01-07 17:30", "--replaces", typo, "--data", data)
		fixed := strings.Fields(strings.TrimPrefix(lineWith(t, out, "wrote"), "wrote "))[0]
		if fixed == typo || fixed != strings.TrimSuffix(typo, ".json")+"-2.json" {
			t.Fatalf("the replacing read is %s, the typo %s", fixed, typo)
		}
		lineWith(t, mustCa(t, day, "show", "t01-A2-youtube", "--data", data), "24h", "views", "640")
	})
}

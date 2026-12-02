package lint

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

const (
	maxFixtureLines = 400
	maxFixtureBytes = 16 << 10
	bigFixtures     = "big-fixtures.txt"
)

func TestFixtureSize(t *testing.T) {
	t.Run("tracked testdata files fit or are listed", func(t *testing.T) {
		text, err := os.ReadFile(bigFixtures)
		if err != nil {
			t.Fatal(err)
		}
		allowed, bad := parseBigFixtures(string(text))
		for _, b := range bad {
			t.Error(b)
		}
		root := filepath.Join("..", "..")
		out, err := testexec.Command(t, "git", "-C", root, "ls-files", "-z", "--", ":(glob)**/testdata/**").Output()
		if err != nil {
			t.Fatal(err)
		}
		files := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
		if len(files) < 5 {
			t.Fatalf("git ls-files found only %d testdata files; the test is not reaching the module", len(files))
		}
		for _, f := range files {
			data, err := os.ReadFile(filepath.Join(root, f))
			if err != nil {
				t.Fatal(err)
			}
			problem, listed := oversized(f, data), allowed[f] != ""
			switch {
			case problem != "" && !listed:
				t.Error(problem)
			case problem == "" && listed:
				t.Errorf("%s fits within %d lines and %d bytes now; remove it from internal/lint/%s", f, maxFixtureLines, maxFixtureBytes, bigFixtures)
			}
			delete(allowed, f)
		}
		for f := range allowed {
			t.Errorf("internal/lint/%s lists %s, which git does not track; remove the line", bigFixtures, f)
		}
	})

	for _, c := range []struct {
		name, data string
		over       bool
	}{
		{"small", "a\n", false},
		{"400 lines", strings.Repeat("a\n", 400), false},
		{"401 lines", strings.Repeat("a\n", 401), true},
		{"401 lines without a final newline", strings.Repeat("a\n", 400) + "a", true},
		{"16 KB", strings.Repeat("a", maxFixtureBytes), false},
		{"over 16 KB", strings.Repeat("a", maxFixtureBytes+1), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := oversized("testdata/x.json", []byte(c.data)) != ""; got != c.over {
				t.Fatalf("oversized = %v, want %v", got, c.over)
			}
		})
	}

	t.Run("a listed file needs a reason", func(t *testing.T) {
		allowed, bad := parseBigFixtures("# note\n\ntestdata/a.json  trimmed later\ntestdata/b.json\n")
		if allowed["testdata/a.json"] != "trimmed later" || len(bad) != 1 || !strings.Contains(bad[0], "testdata/b.json") {
			t.Fatalf("got %q and %q", allowed, bad)
		}
	})
}

func oversized(name string, data []byte) string {
	lines := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		lines++
	}
	if lines <= maxFixtureLines && len(data) <= maxFixtureBytes {
		return ""
	}
	return fmt.Sprintf("%s has %d lines and %d bytes; the limit is %d lines and %d bytes. Keep only the fields a test uses, or list it with a reason in internal/lint/%s", name, lines, len(data), maxFixtureLines, maxFixtureBytes, bigFixtures)
}

func parseBigFixtures(text string) (map[string]string, []string) {
	allowed, bad := map[string]string{}, []string(nil)
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		path, reason, _ := strings.Cut(line, " ")
		if reason = strings.TrimSpace(reason); reason == "" {
			bad = append(bad, fmt.Sprintf("internal/lint/%s lists %s without a reason", bigFixtures, path))
			continue
		}
		allowed[path] = reason
	}
	return allowed, bad
}

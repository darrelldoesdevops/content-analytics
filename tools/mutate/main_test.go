package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

const (
	unchecked = `package retention

func Check(elapsed, watch float64) bool {
	return true
}
`
	checked = `package retention

func Check(elapsed, watch float64) bool {
	if elapsed <= 0 || elapsed > 1 || watch < 0 {
		return false
	}
	return true
}
`
	clamp = `
func Clamp(x float64) float64 {
	if x > 1 {
		return 1
	}
	return x
}
`
	upperBoundsOnly = `package retention

import "testing"

func TestCheck(t *testing.T) {
	if !Check(0.5, 0.8) || Check(1.2, 0.8) {
		t.Error("a good point was refused or elapsed above 1 was kept")
	}
}
`
	everyBound = `package retention

import "testing"

func TestCheck(t *testing.T) {
	for _, c := range []struct {
		elapsed, watch float64
		ok             bool
	}{{0.5, 0.8, true}, {1, 0, true}, {0, 0.8, false}, {1.2, 0.8, false}, {0.5, -0.1, false}} {
		if Check(c.elapsed, c.watch) != c.ok {
			t.Errorf("Check(%v, %v) = %v", c.elapsed, c.watch, !c.ok)
		}
	}
}
`
	readOnlyLeftover = `package retention

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLeavesAReadOnlyFolder(t *testing.T) {
	dir, err := os.MkdirTemp("", "leftover-")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "f"), nil, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o555); err != nil {
		t.Fatal(err)
	}
}
`
)

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := testexec.Command(t, "git", append([]string{"-c", "user.name=mutate", "-c", "user.email=mutate@localhost"}, args...)...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func write(t *testing.T, dir, name, src string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
}

func branch(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	write(t, dir, "go.mod", "module example.com/retention\n\ngo 1.24\n")
	write(t, dir, "retention.go", unchecked)
	git(t, dir, "init", "-q", "-b", "main")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")
	git(t, dir, "checkout", "-q", "-b", "work")
	return dir
}

func mutate(t *testing.T, dir string) (string, error) {
	t.Helper()
	cmd := testexec.Command(t, testexec.Build(t, "mutate", "."), "-base", "main", "-workers", "4")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestSurvivingMutantFailsAndIsNamed(t *testing.T) {
	dir := branch(t)
	write(t, dir, "retention.go", checked+clamp)
	write(t, dir, "retention_test.go", upperBoundsOnly)
	out, err := mutate(t, dir)
	if err == nil {
		t.Fatalf("mutate passed with only the upper bounds tested:\n%s", out)
	}
	for _, want := range []string{
		"retention.go:4:42: boundary: `watch < 0` became `watch <= 0`; the tests of example.com/retention run it and still pass",
		"retention.go:4:13: boundary: `elapsed <= 0` became `elapsed < 0`",
		"retention.go:4:5: operand: ",
		"retention.go:11:7: boundary: `x > 1` became `x >= 1`; no test runs this line",
		"7 of 13 mutants survived in the Go lines changed since main",
		"//nomutant:<change>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestCaughtMutantsPass(t *testing.T) {
	dir := branch(t)
	write(t, dir, "retention.go", checked)
	write(t, dir, "retention_test.go", everyBound)
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "check every bound")
	out, err := mutate(t, dir)
	if err != nil || !strings.Contains(out, "tests caught all 11 mutants in the Go lines changed since main") {
		t.Fatalf("mutate (%v):\n%s", err, out)
	}
}

func TestLeavesNoTempFiles(t *testing.T) {
	dir := branch(t)
	write(t, dir, "retention.go", checked)
	write(t, dir, "retention_test.go", everyBound)
	write(t, dir, "leftover_test.go", readOnlyLeftover)
	tmp := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.WalkDir(tmp, func(path string, d os.DirEntry, err error) error {
			if err == nil && d.IsDir() {
				_ = os.Chmod(path, 0o700)
			}
			return nil
		})
	})
	cmd := testexec.Command(t, testexec.Build(t, "mutate", "."), "-base", "main", "-workers", "4")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TMPDIR="+tmp)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("mutate (%v):\n%s", err, out)
	}
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range left {
		t.Errorf("mutate left %s in TMPDIR after a test there made a read-only folder", e.Name())
	}
}

func TestNoChangedLinesPass(t *testing.T) {
	out, err := mutate(t, branch(t))
	if err != nil || !strings.Contains(out, "no mutants in the Go lines changed since main") {
		t.Fatalf("mutate (%v):\n%s", err, out)
	}
}

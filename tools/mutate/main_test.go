package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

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
	slowTest = `package retention

import (
	"fmt"
	"os"
	"syscall"
	"testing"
	"time"
)

func TestSlow(t *testing.T) {
	group, err := syscall.Getpgid(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(os.Getenv("MUTATE_STARTED"), []byte(fmt.Sprint(os.Getpid(), " ", group)), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(5 * time.Minute)
}
`
	alwaysFails = `package retention

import "testing"

func TestCheck(t *testing.T) {
	t.Error("the fixture fails on its own")
}
`
	checkMain = `package main

import (
	"fmt"
	"os"
	"strconv"

	"example.com/retention"
)

func main() {
	e, _ := strconv.ParseFloat(os.Args[1], 64)
	w, _ := strconv.ParseFloat(os.Args[2], 64)
	fmt.Println(retention.Check(e, w))
}
`
	checkBinaryTest = `package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBinary(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "check")
	if out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	for _, c := range [][3]string{{"0.5", "0.8", "true"}, {"1", "0", "true"}, {"0", "0.8", "false"}, {"1.2", "0.8", "false"}, {"0.5", "-0.1", "false"}} {
		out, err := exec.Command(bin, c[0], c[1]).Output()
		if err != nil || strings.TrimSpace(string(out)) != c[2] {
			t.Errorf("check %s %s = %q, %v; want %s", c[0], c[1], out, err, c[2])
		}
	}
}
`
	logged = `
func Log(n int) {
	line := []int{n}
	sink(line)
}

func sink([]int) {}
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

func mutate(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	tmp, cache := t.TempDir(), t.TempDir()
	cmd := testexec.Command(t, testexec.Build(t, "mutate", "."), append([]string{"-base", "main", "-workers", "4"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TMPDIR="+tmp, "GOCACHE="+cache)
	out, err := cmd.CombinedOutput()
	isEmpty(t, tmp, "TMPDIR")
	isEmpty(t, cache, "the shared GOCACHE")
	return string(out), err
}

func isEmpty(t *testing.T, dir, what string) {
	t.Helper()
	left, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range left {
		t.Errorf("mutate left %s in %s", e.Name(), what)
	}
}

func TestSurvivingMutantFailsAndIsNamed(t *testing.T) {
	t.Parallel()
	dir := branch(t)
	write(t, dir, "retention.go", checked+clamp)
	write(t, dir, "retention_test.go", upperBoundsOnly)
	write(t, dir, "strict.go", "//go:build verify\n\npackage retention\n\nfunc Strict(x float64) bool { return x > 2 }\n")
	out, err := mutate(t, dir, "-tags", "verify")
	if err == nil {
		t.Fatalf("mutate passed with only the upper bounds tested:\n%s", out)
	}
	for _, want := range []string{
		"retention.go:4:42: boundary: `watch < 0` became `watch <= 0`; the tests of example.com/retention run it and still pass",
		"retention.go:4:13: boundary: `elapsed <= 0` became `elapsed < 0`",
		"retention.go:4:5: operand: ",
		"retention.go:11:7: boundary: `x > 1` became `x >= 1`; no test runs this line",
		"retention.go:14:9: return: `return x` became `return 0`; no test runs this line",
		"strict.go:5:40: boundary: `x > 2` became `x >= 2`; no test runs this line",
		"12 of 18 mutants survived in the Go lines changed since main",
		"//nomutant:<change>",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestCaughtMutantsPass(t *testing.T) {
	t.Parallel()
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
	t.Parallel()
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
	t.Parallel()
	out, err := mutate(t, branch(t))
	if err != nil || !strings.Contains(out, "no mutants in the Go lines changed since main") {
		t.Fatalf("mutate (%v):\n%s", err, out)
	}
}

func TestStopLeavesNoFolderOrTestRunning(t *testing.T) {
	t.Parallel()
	stopWhileATestRuns(t, slowTest, syscall.SIGTERM)
}

func TestSecondCtrlCStillLeavesNoFolder(t *testing.T) {
	t.Parallel()
	stopWhileATestRuns(t, slowTest, syscall.SIGINT, syscall.SIGINT)
}

func TestStopWhileMutantsRunLeavesNoFolderOrTestRunning(t *testing.T) {
	t.Parallel()
	stopWhileATestRuns(t, strings.Replace(slowTest, "func TestSlow(t *testing.T) {\n", "func TestSlow(t *testing.T) {\n\tif Check(0.5, 0.8) {\n\t\treturn\n\t}\n", 1), syscall.SIGTERM)
}

func stopWhileATestRuns(t *testing.T, test string, signals ...syscall.Signal) {
	t.Helper()
	dir := branch(t)
	write(t, dir, "retention.go", checked)
	write(t, dir, "retention_test.go", test)
	tmp, cache := t.TempDir(), t.TempDir()
	started := filepath.Join(t.TempDir(), "started")
	cmd := testexec.Command(t, testexec.Build(t, "mutate", "."), "-base", "main", "-workers", "4")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TMPDIR="+tmp, "GOCACHE="+cache, "MUTATE_STARTED="+started)
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	var pid, group int
	for deadline := time.Now().Add(2 * time.Minute); ; time.Sleep(100 * time.Millisecond) {
		b, _ := os.ReadFile(started)
		if n, _ := fmt.Sscan(string(b), &pid, &group); n == 2 {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatalf("the slow test never started:\n%s", out.String())
		}
	}
	if group == syscall.Getpgrp() {
		_ = cmd.Process.Kill()
		t.Fatalf("the slow test %d runs in this test's own process group; mutate must start each go test in a new group", pid)
	}
	for _, s := range signals {
		if err := cmd.Process.Signal(s); err != nil && !errors.Is(err, os.ErrProcessDone) {
			t.Fatal(err)
		}
		time.Sleep(200 * time.Millisecond)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		if err == nil || !strings.Contains(out.String(), "stopped by a signal") {
			t.Errorf("mutate after %v (%v):\n%s", signals, err, out.String())
		}
	case <-time.After(time.Minute):
		_ = cmd.Process.Kill()
		t.Fatalf("mutate still runs a minute after %v", signals)
	}
	for deadline := time.Now().Add(10 * time.Second); syscall.Kill(-group, 0) == nil; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			_ = syscall.Kill(-group, syscall.SIGKILL)
			t.Errorf("go test's process group %d, with test %d, still runs after mutate stopped", group, pid)
			break
		}
	}
	isEmpty(t, tmp, fmt.Sprintf("TMPDIR after %v", signals))
	isEmpty(t, cache, fmt.Sprintf("the shared GOCACHE after %v", signals))
}

func TestFailingTestsBeforeMutationFail(t *testing.T) {
	t.Parallel()
	dir := branch(t)
	write(t, dir, "retention.go", checked)
	write(t, dir, "retention_test.go", alwaysFails)
	out, err := mutate(t, dir)
	if err == nil || !strings.Contains(out, "the tests of example.com/retention fail before any mutation") || !strings.Contains(out, "the fixture fails on its own") {
		t.Fatalf("mutate (%v):\n%s", err, out)
	}
}

func TestLinesRunOnlyThroughABuiltBinaryCount(t *testing.T) {
	t.Parallel()
	dir := branch(t)
	git(t, dir, "checkout", "-q", "main")
	for _, d := range []string{"cmd/check", "other"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	write(t, dir, "cmd/check/main.go", checkMain)
	write(t, dir, "cmd/check/main_test.go", checkBinaryTest)
	write(t, dir, "other/other.go", "package other\n\nfunc One() int { return 1 }\n")
	write(t, dir, "other/other_test.go", "package other\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Error(\"One() != 1\")\n\t}\n}\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "a binary, the test that runs it, and a package that does not import retention")
	git(t, dir, "checkout", "-q", "-B", "work")
	write(t, dir, "retention.go", checked)
	out, err := mutate(t, dir)
	if err != nil || !strings.Contains(out, "tests caught all 11 mutants") {
		t.Fatalf("mutate (%v):\n%s", err, out)
	}
}

func TestSkippedCodeIsNamed(t *testing.T) {
	t.Parallel()
	dir := branch(t)
	write(t, dir, "retention.go", checked+logged)
	write(t, dir, "retention_windows.go", "package retention\n\nfunc Win(a int) bool { return a < 1 }\n")
	write(t, dir, "gen.go", "// Code generated by hand. DO NOT EDIT.\n\npackage retention\n\nfunc Gen(a int) bool { return a < 1 }\n")
	write(t, dir, "retention_test.go", everyBound+"\nfunc TestLog(t *testing.T) { Log(1) }\n")
	out, err := mutate(t, dir)
	if err != nil {
		t.Fatalf("mutate (%v):\n%s", err, out)
	}
	for _, want := range []string{
		"retention_windows.go: not mutated: no package in the default build",
		"gen.go: not mutated: generated code\n",
		"retention.go:12:2: remove: removed `sink(line)`; did not build, so no test checked it: ",
		"declared and not used: line",
		"tests caught all 11 mutants in the Go lines changed since main",
		"1 did not build",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestDiffReadingIgnoresLocalConfigAndHeaderLookalikes(t *testing.T) {
	t.Parallel()
	dir := branch(t)
	git(t, dir, "config", "diff.mnemonicPrefix", "true")
	git(t, dir, "config", "diff.interHunkContext", "20")
	write(t, dir, "retention.go", strings.Replace(checked, "package retention\n", "package retention\n\nvar banner = `\n++ banner\n`\n", 1))
	write(t, dir, "retention_test.go", upperBoundsOnly)
	out, err := mutate(t, dir)
	if err == nil || !strings.Contains(out, "boundary: `watch < 0` became `watch <= 0`") {
		t.Fatalf("mutate (%v) missed the changed lines after a line starting with ++:\n%s", err, out)
	}
}

func TestChangedFileWithASpaceInItsNameIsMutated(t *testing.T) {
	t.Parallel()
	dir := branch(t)
	write(t, dir, "retention.go", checked)
	write(t, dir, "retention_test.go", everyBound+"\nfunc TestClamp(t *testing.T) { Clamp(0.5) }\n")
	write(t, dir, "clamp y.go", "package retention\n"+clamp)
	git(t, dir, "add", "clamp y.go")
	out, err := mutate(t, dir)
	if err == nil || !strings.Contains(out, "clamp y.go:4:7: boundary: `x > 1` became `x >= 1`; the tests of example.com/retention run it and still pass") {
		t.Fatalf("mutate (%v) skipped the changed file whose name has a space:\n%s", err, out)
	}
}

func TestBadArgumentsGetTheUsage(t *testing.T) {
	for _, args := range [][]string{{"-workers", "0"}, {"-workers", "-1"}, {"-base", "main", "extra"}, {"-nope"}} {
		if err := run(context.Background(), args, io.Discard); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("%q: want the usage error, got %v", args, err)
		}
	}
}

var errWrite = errors.New("the writer broke")

type brokenWriter struct {
	bytes.Buffer
	writes int
}

func (b *brokenWriter) Write(p []byte) (int, error) {
	if b.writes == 0 {
		return 0, errWrite
	}
	b.writes--
	return b.Buffer.Write(p)
}

func TestRunWithNothingToTest(t *testing.T) {
	noMutants := `^mutate: no mutants in the Go lines changed since main \([0-9a-f]{7}\)%s\n$`
	for _, c := range []struct {
		name, out, err string
		args           []string
		setup          func(t *testing.T, dir string)
		broken         bool
	}{
		{name: "no change", out: fmt.Sprintf(noMutants, "")},
		{name: "one worker", args: []string{"-workers", "1"}, out: fmt.Sprintf(noMutants, "")},
		{name: "only tests and testdata changed", out: fmt.Sprintf(noMutants, ""), setup: func(t *testing.T, dir string) {
			write(t, dir, "retention_test.go", upperBoundsOnly)
			git(t, dir, "add", ".")
			git(t, dir, "commit", "-q", "-m", "a test")
			write(t, dir, "retention_test.go", everyBound)
			if err := os.MkdirAll(filepath.Join(dir, "testdata"), 0o700); err != nil {
				t.Fatal(err)
			}
			write(t, dir, "testdata/f.go", "package f\n\nfunc F(a int) bool { return a > 1 }\n")
		}},
		{name: "only excused lines", out: fmt.Sprintf(noMutants, "; 2 excused"), setup: func(t *testing.T, dir string) {
			write(t, dir, "retention.go", unchecked+"\nfunc Inc(x int) int { return x + 1 } //nomutant:arithmetic,return the fixture counts excused mutants\n")
		}},
		{name: "a broken writer", broken: true, err: errWrite.Error()},
		{name: "a base with no merge base", args: []string{"-base", "nope"}, err: "no merge base with nope; in CI, check out with fetch-depth: 0: git merge-base nope HEAD: exit status 128: fatal: "},
		{name: "a changed file that does not parse", err: "retention.go:3:13: expected ')'", setup: func(t *testing.T, dir string) {
			write(t, dir, "retention.go", "package retention\n\nfunc Check(\n")
		}},
		{name: "a go.mod go list refuses", err: "go list", setup: func(t *testing.T, dir string) {
			write(t, dir, "go.mod", "module example.com/retention\n\ngo nonsense\n")
			write(t, dir, "retention.go", checked)
		}},
		{name: "no temp folder", err: "missing: no such file or directory", setup: func(t *testing.T, dir string) {
			write(t, dir, "retention.go", checked)
			t.Setenv("TMPDIR", filepath.Join(dir, "missing"))
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := branch(t)
			if c.setup != nil {
				c.setup(t, dir)
			}
			t.Chdir(dir)
			w := &brokenWriter{writes: 10}
			if c.broken {
				w.writes = 0
			}
			err := run(context.Background(), append([]string{"-base", "main"}, c.args...), w)
			if c.err == "" && (err != nil || !regexp.MustCompile(c.out).MatchString(w.String())) {
				t.Errorf("run (%v) printed %q; want %s", err, w.String(), c.out)
			}
			if c.err != "" && (err == nil || !strings.Contains(err.Error(), c.err)) {
				t.Errorf("run (%v) printed %q; want an error with %q", err, w.String(), c.err)
			}
		})
	}
}

func TestReportNamesEachMutantAndCountsEveryVerdict(t *testing.T) {
	ms, _, err := mutants("p.go", []byte("package p\n\nfunc Less(a, b int) bool { return a < b }\n"), map[int]bool{3: true})
	if err != nil || len(ms) == 0 {
		t.Fatalf("mutants: %v, %v", ms, err)
	}
	m := ms[0]
	since := "the Go lines changed since main"
	all := []mutant{m, m, m, m, m, m}
	slow := "the tests of example.com/p ran past 1s, then past 3s"
	results := []result{
		{verdict: survived, ran: []string{"example.com/p"}},
		{verdict: caught},
		{verdict: unbuilt, why: "declared and not used: x"},
		{err: errors.New("disk full")},
		{verdict: unrun},
		{verdict: hung, why: slow},
	}
	var out bytes.Buffer
	err = report(&out, all, results, since, 0, time.Now())
	want := m.String() + "; did not build, so no test checked it: declared and not used: x\n" +
		m.String() + "; counted as caught: " + slow + "\n" +
		m.String() + "; the tests of example.com/p run it and still pass\n" +
		m.String() + "; could not be tested: disk full\n" +
		m.String() + "; no test runs this line\n"
	if out.String() != want || err == nil || !strings.HasPrefix(err.Error(), "2 of 4 mutants survived in "+since+" (0s); 1 did not build, 1 could not be tested.") {
		t.Errorf("report printed\n%s\nand returned %v; want\n%s", out.String(), err, want)
	}
	out.Reset()
	if err := report(&out, all[:3], []result{{verdict: caught}, {verdict: unbuilt, why: "declared and not used: x"}, {verdict: hung, why: slow}}, since, 2, time.Now()); err != nil ||
		out.String() != m.String()+"; did not build, so no test checked it: declared and not used: x\n"+m.String()+"; counted as caught: "+slow+"\nmutate: tests caught all 2 mutants in "+since+"; 1 did not build, 2 excused, 0s\n" {
		t.Errorf("report printed %q and returned %v", out.String(), err)
	}
	for writes := range 2 {
		if err := report(&brokenWriter{writes: writes}, all, results, since, 0, time.Now()); !errors.Is(err, errWrite) {
			t.Errorf("a writer that breaks after %d writes: report returned %v", writes, err)
		}
	}
	if err := report(&brokenWriter{writes: 1}, all[:1], results[1:2], since, 0, time.Now()); !errors.Is(err, errWrite) {
		t.Errorf("a writer that breaks on the summary: report returned %v", err)
	}
}

func TestGoEnvDropsTheOuterOverlayAndCoverFlags(t *testing.T) {
	t.Setenv("GOFLAGS", "-overlay=outer.json -race -coverpkg=a -cover -covermode=set")
	env := goEnv("/tmp/m/gocache", "/tmp/m/1", "-overlay=inner.json")
	want := []string{"GOFLAGS=-race -modcacherw -overlay=inner.json", "GOCACHE=/tmp/m/gocache", "TMPDIR=/tmp/m/1", "GOTMPDIR=/tmp/m/1"}
	if got := env[len(env)-4:]; !slices.Equal(got, want) {
		t.Errorf("goEnv ends with %q; want %q", got, want)
	}
}

func TestGoTestExitingWithNoEventsIsAnError(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte("#!/bin/sh\necho 'go: something broke' >&2\nexit 3\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	v, _, err := goTest(context.Background(), []string{"PATH=" + bin}, time.Minute, "./...")
	if err == nil || !strings.Contains(err.Error(), "something broke") {
		t.Errorf("go test exited 3 with no events: verdict %d, error %v", v, err)
	}
}

func TestTestsThatRunPastTheLimitRunOnceMoreWithMoreTime(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "go.mod", "module example.com/slow\n\ngo 1.24\n")
	write(t, dir, "slow_test.go", `package slow

import (
	"os"
	"testing"
	"time"
)

func TestSlow(t *testing.T) {
	if _, err := os.Stat(os.Getenv("MUTATE_RAN")); err == nil && os.Getenv("MUTATE_ALWAYS_SLOW") == "" {
		return
	}
	if err := os.WriteFile(os.Getenv("MUTATE_RAN"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Minute)
}
`)
	t.Chdir(dir)
	for _, c := range []struct {
		name, always string
		want         verdict
		why          string
	}{
		{"slow only the first time", "", survived, ""},
		{"slow every time", "1", hung, "the tests of . ran past 1s, then past 3s"},
	} {
		env := append(goEnv(os.Getenv("GOCACHE"), t.TempDir()), "MUTATE_RAN="+filepath.Join(t.TempDir(), "ran"), "MUTATE_ALWAYS_SLOW="+c.always)
		v, why, err := testWithin(context.Background(), env, ".", time.Second)
		if v != c.want || why != c.why || err != nil {
			t.Errorf("%s: verdict %d, %q, %v; want %d, %q", c.name, v, why, err, c.want, c.why)
		}
	}
}

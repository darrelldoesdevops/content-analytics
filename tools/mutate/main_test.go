package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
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
	time.Sleep(time.Minute)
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

func mutate(t *testing.T, dir string) (string, error) {
	t.Helper()
	cmd := testexec.Command(t, testexec.Build(t, "mutate", "."), "-base", "main", "-workers", "4")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestSurvivingMutantFailsAndIsNamed(t *testing.T) {
	t.Parallel()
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
		"retention.go:14:9: return: `return x` became `return 0`; no test runs this line",
		"9 of 15 mutants survived in the Go lines changed since main",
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
	dir := branch(t)
	write(t, dir, "retention.go", checked)
	write(t, dir, "retention_test.go", slowTest)
	tmp := t.TempDir()
	started := filepath.Join(t.TempDir(), "started")
	cmd := testexec.Command(t, testexec.Build(t, "mutate", "."), "-base", "main", "-workers", "4")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "TMPDIR="+tmp, "MUTATE_STARTED="+started)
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
	if err := cmd.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err := <-exited:
		if err == nil || !strings.Contains(out.String(), "stopped by a signal") {
			t.Errorf("mutate after SIGTERM (%v):\n%s", err, out.String())
		}
	case <-time.After(time.Minute):
		_ = cmd.Process.Kill()
		t.Fatal("mutate still runs a minute after SIGTERM")
	}
	for deadline := time.Now().Add(10 * time.Second); syscall.Kill(-group, 0) == nil; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			_ = syscall.Kill(-group, syscall.SIGKILL)
			t.Errorf("go test's process group %d, with test %d, still runs after mutate stopped", group, pid)
			break
		}
	}
	left, err := os.ReadDir(tmp)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range left {
		t.Errorf("mutate left %s in TMPDIR after SIGTERM", e.Name())
	}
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
	write(t, dir, "retention.go", checked)
	if err := os.MkdirAll(filepath.Join(dir, "cmd", "check"), 0o700); err != nil {
		t.Fatal(err)
	}
	write(t, dir, "cmd/check/main.go", checkMain)
	write(t, dir, "cmd/check/main_test.go", checkBinaryTest)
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
	write(t, dir, "retention_test.go", everyBound+"\nfunc TestLog(t *testing.T) { Log(1) }\n")
	out, err := mutate(t, dir)
	if err != nil {
		t.Fatalf("mutate (%v):\n%s", err, out)
	}
	for _, want := range []string{
		"retention_windows.go: not mutated: no package in the default build",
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

func TestWorkersMustBeAtLeastOne(t *testing.T) {
	for _, n := range []string{"0", "-1"} {
		if err := run(context.Background(), []string{"-workers", n}, io.Discard); err == nil || !strings.Contains(err.Error(), "usage") {
			t.Errorf("-workers %s: want the usage error, got %v", n, err)
		}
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

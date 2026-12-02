// Package testexec is the only way a test runs a process. It runs git, go,
// plutil and bash, and binaries Build made from this repo, never a real
// login or browser such as vercel, gh or chrome. Main gives a package's tests
// a temp HOME, and Command refuses to run while HOME is not a temp dir.
package testexec

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
)

// Tools are the commands a test may run by name.
var Tools = []string{"git", "go", "plutil", "bash"}

var (
	mu    sync.Mutex
	built []string
)

// Main runs a package's tests with HOME set to a fresh temp dir. Call it from
// TestMain.
func Main(m *testing.M) {
	home, err := os.MkdirTemp("", "testexec-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "testexec:", err)
		os.Exit(1)
	}
	if err := os.Setenv("HOME", home); err != nil {
		fmt.Fprintln(os.Stderr, "testexec:", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}

// Command is exec.Command for one of Tools or a binary Build made. It fails
// the test for any other binary, or while HOME is not inside the temp dir.
func Command(t testing.TB, name string, args ...string) *exec.Cmd {
	t.Helper()
	if err := allowed(name); err != nil {
		t.Fatal(err)
	}
	return exec.Command(name, args...)
}

func allowed(name string) error {
	mu.Lock()
	ok := slices.Contains(Tools, name) || slices.Contains(built, name)
	mu.Unlock()
	if !ok {
		return fmt.Errorf("testexec: refusing to run %s: tests run only %s or a binary testexec.Build made", name, strings.Join(Tools, ", "))
	}
	return homeIsTemp()
}

// Available reports whether one of Tools is on PATH.
func Available(name string) bool {
	if !slices.Contains(Tools, name) {
		return false
	}
	_, err := exec.LookPath(name)
	return err == nil
}

// Build runs go build on pkg with flags into a temp dir and returns the
// binary's path, which Command then runs.
func Build(t testing.TB, name, pkg string, flags ...string) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), name)
	args := append(append([]string{"build", "-o", bin}, flags...), pkg)
	if out, err := Command(t, "go", args...).CombinedOutput(); err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	mu.Lock()
	built = append(built, bin)
	mu.Unlock()
	return bin
}

func homeIsTemp() error {
	home := os.Getenv("HOME")
	rel, err := filepath.Rel(os.TempDir(), home)
	if home == "" || err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("testexec: refusing to run a process with HOME=%q, which is not a temp dir; call testexec.Main from TestMain", home)
	}
	return nil
}

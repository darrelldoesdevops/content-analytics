// Package testexec is the only way a test runs a process. It runs git, go,
// plutil and bash, and binaries Build made from this repo, never a real
// login or browser such as vercel, gh or chrome. Main gives a package's tests
// a temp HOME, and Command refuses to run while HOME is not a temp dir. The
// tests keep the real Go module and build caches, so a temp HOME stays small
// and Main can delete it.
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
	"time"
)

// Tools are the commands a test may run by name.
var Tools = []string{"git", "go", "plutil", "bash"}

var (
	mu    sync.Mutex
	built []string
)

const (
	homePrefix = "testexec-home-"
	staleAfter = 6 * time.Hour
)

// Main runs a package's tests with HOME set to a fresh temp dir. Call it from
// TestMain. It first deletes temp HOMEs older than six hours that killed runs
// left behind.
func Main(m *testing.M) {
	sweep(os.TempDir(), time.Now().Add(-staleAfter))
	if err := keepGoCaches(); err != nil {
		fmt.Fprintln(os.Stderr, "testexec:", err)
		os.Exit(1)
	}
	home, err := os.MkdirTemp("", homePrefix)
	if err != nil {
		fmt.Fprintln(os.Stderr, "testexec:", err)
		os.Exit(1)
	}
	if err := os.Setenv("HOME", home); err != nil {
		fmt.Fprintln(os.Stderr, "testexec:", err)
		os.Exit(1)
	}
	code := m.Run()
	if err := removeAll(home); err != nil {
		fmt.Fprintln(os.Stderr, "testexec: could not delete the temp HOME:", err)
	}
	os.Exit(code)
}

func keepGoCaches() error {
	names := []string{"GOMODCACHE", "GOCACHE", "GOPATH"}
	if !slices.ContainsFunc(names, func(n string) bool { return os.Getenv(n) == "" }) {
		return nil
	}
	if _, err := exec.LookPath("go"); err != nil {
		return nil
	}
	out, err := exec.Command("go", append([]string{"env"}, names...)...).Output()
	if err != nil {
		return fmt.Errorf("go env: %w", err)
	}
	values := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(values) != len(names) {
		return fmt.Errorf("go env printed %d lines, want %d", len(values), len(names))
	}
	for i, name := range names {
		if os.Getenv(name) == "" {
			if err := os.Setenv(name, values[i]); err != nil {
				return err
			}
		}
	}
	return nil
}

func sweep(root string, cutoff time.Time) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), homePrefix) {
			continue
		}
		if info, err := e.Info(); err == nil && info.ModTime().Before(cutoff) {
			_ = removeAll(filepath.Join(root, e.Name()))
		}
	}
}

func removeAll(dir string) error {
	if os.RemoveAll(dir) == nil {
		return nil
	}
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(path, 0o700)
		}
		return nil
	})
	return os.RemoveAll(dir)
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

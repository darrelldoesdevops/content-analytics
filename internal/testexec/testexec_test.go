package testexec

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMain(m *testing.M) { Main(m) }

func TestAllowed(t *testing.T) {
	for _, c := range []struct {
		name, refusal string
	}{
		{"git", ""},
		{"vercel", "refusing to run vercel"},
		{"gh", "refusing to run gh"},
		{"chrome", "refusing to run chrome"},
		{"/usr/bin/curl", "refusing to run /usr/bin/curl"},
	} {
		if err := allowed(c.name); (err == nil) != (c.refusal == "") || (err != nil && !strings.Contains(err.Error(), c.refusal)) {
			t.Errorf("%s: %v, want %q", c.name, err, c.refusal)
		}
	}

	t.Run("refuses while HOME is not a temp dir", func(t *testing.T) {
		for _, home := range []string{"", "/Users/made-up", "/home/made-up"} {
			t.Setenv("HOME", home)
			if err := allowed("git"); err == nil || !strings.Contains(err.Error(), "not a temp dir") {
				t.Errorf("HOME=%q: %v", home, err)
			}
		}
	})
}

func TestGoCachesOutsideTempHome(t *testing.T) {
	if !Available("go") {
		t.Skip("go is not on PATH")
	}
	home := os.Getenv("HOME")
	for _, name := range []string{"GOMODCACHE", "GOCACHE"} {
		out, err := Command(t, "go", "env", name).Output()
		if err != nil {
			t.Fatalf("go env %s: %v", name, err)
		}
		dir := strings.TrimSpace(string(out))
		if rel, err := filepath.Rel(home, dir); dir == "" || err != nil || !strings.HasPrefix(rel, "..") {
			t.Errorf("go env %s = %q, inside the temp HOME %q; Main must keep the real one", name, dir, home)
		}
	}
}

func TestSweep(t *testing.T) {
	root := t.TempDir()
	stale := filepath.Join(root, homePrefix+"1")
	fresh := filepath.Join(root, homePrefix+"2")
	other := filepath.Join(root, "other-1")
	module := filepath.Join(stale, "go", "pkg", "mod", "example.com", "m@v1.0.0")
	for _, dir := range []string{module, fresh, other} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(module, "m.go"), []byte("package m\n"), 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(module, 0o555); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-7 * time.Hour)
	for _, dir := range []string{stale, other} {
		if err := os.Chtimes(dir, old, old); err != nil {
			t.Fatal(err)
		}
	}

	sweep(root, time.Now().Add(-staleAfter))

	if _, err := os.Stat(stale); !os.IsNotExist(err) {
		t.Errorf("%s older than %s with a read-only module cache is still there: %v", stale, staleAfter, err)
	}
	for _, dir := range []string{fresh, other} {
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s should stay: %v", dir, err)
		}
	}
}

package secretfile_test

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/secretfile"
	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

func repo(t *testing.T, gitignore string) string {
	t.Helper()
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	git(t, dir, "init", "--quiet")
	if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(gitignore), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("MADE_UP=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func git(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := testexec.Command(t, "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestOpen(t *testing.T) {
	t.Run("opens an ignored, untracked file", func(t *testing.T) {
		dir := repo(t, ".env\n")
		f, err := secretfile.Open(filepath.Join(dir, ".env"))
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		if b, err := io.ReadAll(f); err != nil || string(b) != "MADE_UP=1\n" {
			t.Errorf("read %q, %v", b, err)
		}
	})

	t.Run("refuses a file git does not ignore", func(t *testing.T) {
		dir := repo(t, "")
		if _, err := secretfile.Open(filepath.Join(dir, ".env")); !errors.Is(err, secretfile.ErrNotIgnored) {
			t.Fatalf("err = %v; want ErrNotIgnored", err)
		}
	})

	t.Run("refuses an ignored file git tracks", func(t *testing.T) {
		dir := repo(t, ".env\n")
		git(t, dir, "add", "--force", ".env")
		if _, err := secretfile.Open(filepath.Join(dir, ".env")); !errors.Is(err, secretfile.ErrTracked) {
			t.Fatalf("err = %v; want ErrTracked", err)
		}
	})

	t.Run("says a missing ignored file does not exist", func(t *testing.T) {
		dir := repo(t, ".env\n.missing\n")
		if _, err := secretfile.Open(filepath.Join(dir, ".missing")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("err = %v; want fs.ErrNotExist", err)
		}
	})
}

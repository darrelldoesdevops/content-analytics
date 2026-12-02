package datarepo_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/datarepo"
	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := testexec.Command(t, "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, dir, rel, body string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func isolate(t *testing.T) {
	t.Helper()
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
}

func remote(t *testing.T) (bare, data string) {
	t.Helper()
	isolate(t)
	root := t.TempDir()
	bare = filepath.Join(root, "remote.git")
	git(t, root, "init", "--quiet", "--bare", "-b", "main", bare)
	seed := filepath.Join(root, "seed")
	git(t, root, "clone", "--quiet", bare, seed)
	write(t, seed, ".gitignore", "store.sqlite\nstore.sqlite-*\n")
	git(t, seed, "add", ".gitignore")
	git(t, seed, "commit", "--quiet", "-m", "seed")
	git(t, seed, "push", "--quiet", "origin", "HEAD:main")
	data = filepath.Join(root, "data")
	git(t, root, "clone", "--quiet", bare, data)
	return bare, data
}

func pushFromOther(t *testing.T, bare, rel, body, message string) {
	t.Helper()
	other := filepath.Join(t.TempDir(), "other")
	git(t, filepath.Dir(other), "clone", "--quiet", bare, other)
	write(t, other, rel, body)
	git(t, other, "add", rel)
	git(t, other, "commit", "--quiet", "-m", message)
	git(t, other, "push", "--quiet")
}

func TestSave(t *testing.T) {
	const read = "raw/manual/2026-01-07/a.json"

	t.Run("commits only the named files and pushes them", func(t *testing.T) {
		bare, data := remote(t)
		write(t, data, read, "{}\n")
		write(t, data, "raw/manual/2026-01-07/other.json", "{}\n")
		write(t, data, "store.sqlite", "db")
		line, err := datarepo.Save(data, "read t01-A2-tiktok", true, read)
		if err != nil {
			t.Fatal(err)
		}
		if want := `committed and pushed "read t01-A2-tiktok" in ` + data; line != want {
			t.Fatalf("got %q, want %q", line, want)
		}
		if got := git(t, bare, "log", "--format=%s", "main"); got != "read t01-A2-tiktok\nseed" {
			t.Fatalf("remote log:\n%s", got)
		}
		if got := git(t, bare, "show", "--name-only", "--format=", "main"); got != read {
			t.Fatalf("the commit holds:\n%s", got)
		}
		if got := git(t, data, "status", "--porcelain"); got != "?? raw/manual/2026-01-07/other.json" {
			t.Fatalf("status after save:\n%s", got)
		}
	})

	t.Run("skips a folder that is not a git clone", func(t *testing.T) {
		dir := t.TempDir()
		write(t, dir, read, "{}\n")
		line, err := datarepo.Save(dir, "read x", true, read)
		if err != nil || line != "" {
			t.Fatalf("got %q, %v", line, err)
		}
		if _, err := os.Stat(filepath.Join(dir, ".git")); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("made a git repo: %v", err)
		}
	})

	t.Run("skips a folder inside another clone", func(t *testing.T) {
		_, data := remote(t)
		nested := filepath.Join(data, "testdata")
		write(t, nested, read, "{}\n")
		line, err := datarepo.Save(nested, "read x", true, read)
		if err != nil || line != "" {
			t.Fatalf("got %q, %v", line, err)
		}
		if got := git(t, data, "log", "--format=%s"); got != "seed" {
			t.Fatalf("committed into the outer clone:\n%s", got)
		}
	})

	t.Run("without push it only commits", func(t *testing.T) {
		bare, data := remote(t)
		write(t, data, read, "{}\n")
		line, err := datarepo.Save(data, "read x", false, read)
		if err != nil {
			t.Fatal(err)
		}
		if want := `committed "read x" in ` + data + `, not pushed`; line != want {
			t.Fatalf("got %q, want %q", line, want)
		}
		if got := git(t, data, "log", "-1", "--format=%s"); got != "read x" {
			t.Fatalf("local head: %s", got)
		}
		if got := git(t, bare, "log", "-1", "--format=%s", "main"); got != "seed" {
			t.Fatalf("remote head: %s", got)
		}
	})

	t.Run("a failed push keeps the commit and says how to push", func(t *testing.T) {
		bare, data := remote(t)
		git(t, data, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
		write(t, data, read, "{}\n")
		line, err := datarepo.Save(data, "read x", true, read)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(line, `warning: committed "read x" in `+data+" but could not push: ") ||
			!strings.HasSuffix(line, "; push by hand: git -C "+data+" push") || strings.Contains(line, "\n") {
			t.Fatalf("got %q", line)
		}
		if got := git(t, data, "log", "-1", "--format=%s"); got != "read x" {
			t.Fatalf("local head: %s", got)
		}
		if got := git(t, bare, "log", "-1", "--format=%s", "main"); got != "seed" {
			t.Fatalf("remote head: %s", got)
		}
	})

	t.Run("behind the remote it rebases once and pushes", func(t *testing.T) {
		bare, data := remote(t)
		pushFromOther(t, bare, "raw/manual/2026-01-07/b.json", "{}\n", "read from elsewhere")
		write(t, data, read, "{}\n")
		line, err := datarepo.Save(data, "read x", true, read)
		if err != nil {
			t.Fatal(err)
		}
		if want := `committed and pushed "read x" in ` + data; line != want {
			t.Fatalf("got %q, want %q", line, want)
		}
		if got := git(t, bare, "log", "--format=%s", "main"); got != "read x\nread from elsewhere\nseed" {
			t.Fatalf("remote log:\n%s", got)
		}
	})

	t.Run("a rebase that conflicts is undone and the commit stands", func(t *testing.T) {
		bare, data := remote(t)
		pushFromOther(t, bare, read, "theirs\n", "read from elsewhere")
		write(t, data, read, "ours\n")
		line, err := datarepo.Save(data, "read x", true, read)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(line, "warning: ") ||
			!strings.HasSuffix(line, "; push by hand: git -C "+data+" pull --rebase && git -C "+data+" push") {
			t.Fatalf("got %q", line)
		}
		if got := git(t, data, "log", "--format=%s"); got != "read x\nseed" {
			t.Fatalf("local log:\n%s", got)
		}
		if got := git(t, data, "status", "--porcelain"); got != "" {
			t.Fatalf("left the clone mid-rebase:\n%s", got)
		}
		if b, err := os.ReadFile(filepath.Join(data, read)); err != nil || string(b) != "ours\n" {
			t.Fatalf("the Raw read now holds %q, %v", b, err)
		}
	})

	t.Run("nothing new commits nothing", func(t *testing.T) {
		bare, data := remote(t)
		line, err := datarepo.Save(data, "import-sheet t01", true, ".gitignore")
		if err != nil || line != "" {
			t.Fatalf("got %q, %v", line, err)
		}
		if got := git(t, bare, "log", "--format=%s", "main"); got != "seed" {
			t.Fatalf("remote log:\n%s", got)
		}
	})

	t.Run("a file that is not there is an error", func(t *testing.T) {
		_, data := remote(t)
		if line, err := datarepo.Save(data, "read x", true, read); err == nil {
			t.Fatalf("got %q", line)
		}
	})

	t.Run("a failed commit leaves nothing staged", func(t *testing.T) {
		_, data := remote(t)
		write(t, data, ".git/hooks/pre-commit", "#!/bin/sh\nexit 1\n")
		if err := os.Chmod(filepath.Join(data, ".git/hooks/pre-commit"), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, data, read, "{}\n")
		if line, err := datarepo.Save(data, "read x", true, read); err == nil {
			t.Fatalf("got %q", line)
		}
		if got := git(t, data, "status", "--porcelain"); got != "?? raw/" {
			t.Fatalf("status after a failed commit:\n%s", got)
		}
	})

	t.Run("a clone not on a branch is an error", func(t *testing.T) {
		_, data := remote(t)
		git(t, data, "checkout", "--quiet", "--detach")
		write(t, data, read, "{}\n")
		if line, err := datarepo.Save(data, "read x", true, read); err == nil || !strings.Contains(err.Error(), "not on a branch") {
			t.Fatalf("got %q, %v", line, err)
		}
		if got := git(t, data, "log", "--format=%s"); got != "seed" {
			t.Fatalf("local log:\n%s", got)
		}
	})

	t.Run("a clone that does not ignore store.sqlite is an error", func(t *testing.T) {
		isolate(t)
		dir := t.TempDir()
		git(t, dir, "init", "--quiet", "-b", "main")
		write(t, dir, read, "{}\n")
		if line, err := datarepo.Save(dir, "read x", true, read); err == nil || !strings.Contains(err.Error(), "store.sqlite") {
			t.Fatalf("got %q, %v", line, err)
		}
		if got := git(t, dir, "status", "--porcelain"); got != "?? raw/" {
			t.Fatalf("status:\n%s", got)
		}
	})

	t.Run("git variables from a hook do not redirect the commit", func(t *testing.T) {
		_, outer := remote(t)
		_, data := remote(t)
		write(t, data, read, "{}\n")
		t.Setenv("GIT_DIR", filepath.Join(outer, ".git"))
		t.Setenv("GIT_INDEX_FILE", filepath.Join(outer, ".git", "index"))
		line, err := datarepo.Save(data, "read x", false, read)
		if err := os.Unsetenv("GIT_DIR"); err != nil {
			t.Fatal(err)
		}
		if err := os.Unsetenv("GIT_INDEX_FILE"); err != nil {
			t.Fatal(err)
		}
		if err != nil {
			t.Fatalf("got %q, %v", line, err)
		}
		if got := git(t, data, "log", "-1", "--format=%s"); got != "read x" {
			t.Fatalf("data head: %s", got)
		}
		if got := git(t, outer, "log", "--format=%s"); got != "seed" {
			t.Fatalf("committed into the outer repo:\n%s", got)
		}
	})
}

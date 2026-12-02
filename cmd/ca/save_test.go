package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

func gitOut(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := testexec.Command(t, "git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func dataClone(t *testing.T) (bare, data string) {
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
	root := t.TempDir()
	bare = filepath.Join(root, "remote.git")
	gitOut(t, root, "init", "--quiet", "--bare", "-b", "main", bare)
	seed := filepath.Join(root, "seed")
	gitOut(t, root, "clone", "--quiet", bare, seed)
	if err := os.WriteFile(filepath.Join(seed, ".gitignore"), []byte("store.sqlite\nstore.sqlite-*\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitOut(t, seed, "add", ".gitignore")
	gitOut(t, seed, "commit", "--quiet", "-m", "seed")
	gitOut(t, seed, "push", "--quiet", "origin", "HEAD:main")
	data = filepath.Join(root, "data")
	gitOut(t, root, "clone", "--quiet", bare, data)
	return bare, data
}

func TestSave(t *testing.T) {
	day := time.Date(2026, 1, 7, 17, 20, 0, 0, content.Pacific)

	t.Run("import-sheet and read commit and push their Raw reads", func(t *testing.T) {
		bare, data := dataClone(t)
		out := mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		if !strings.Contains(out, `committed and pushed "import-sheet t01" in `+data) {
			t.Fatalf("import said:\n%s", out)
		}
		out = mustCa(t, day, "read", "t01-A2", "tiktok", "--views", "1250", "--at", "2026-01-07 17:05", "--data", data)
		if !strings.Contains(out, `committed and pushed "read t01-A2-tiktok" in `+data) {
			t.Fatalf("read said:\n%s", out)
		}
		if got := gitOut(t, bare, "log", "--format=%s", "main"); got != "read t01-A2-tiktok\nimport-sheet t01\nseed" {
			t.Fatalf("remote log:\n%s", got)
		}
		wrote := strings.Fields(strings.TrimPrefix(lineWith(t, out, "wrote"), "wrote "))[0]
		if got := gitOut(t, bare, "show", "--name-only", "--format=", "main"); got != wrote+"\nstore.sql" {
			t.Fatalf("the read commit holds %q, want %q", got, wrote+"\nstore.sql")
		}
		if got := gitOut(t, bare, "show", "--name-only", "--format=", "main~1"); got != "raw/sheet/2026-01-07/t01-172000.csv\nstore.sql" {
			t.Fatalf("the import commit holds %q", got)
		}
		if got := gitOut(t, data, "status", "--porcelain", "--ignored"); got != "!! store.sqlite" {
			t.Fatalf("status after read:\n%s", got)
		}
	})

	t.Run("no-push commits without pushing", func(t *testing.T) {
		bare, data := dataClone(t)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data, "--no-push")
		out := mustCa(t, day, "read", "t01-A2", "tiktok", "--views", "1250", "--at", "2026-01-07 17:05", "--no-push", "--data", data)
		if !strings.Contains(out, `committed "read t01-A2-tiktok" in `+data+", not pushed") {
			t.Fatalf("read said:\n%s", out)
		}
		if got := gitOut(t, data, "log", "--format=%s"); got != "read t01-A2-tiktok\nimport-sheet t01\nseed" {
			t.Fatalf("local log:\n%s", got)
		}
		if got := gitOut(t, bare, "log", "--format=%s", "main"); got != "seed" {
			t.Fatalf("remote log:\n%s", got)
		}
	})

	t.Run("a failed push warns and still succeeds", func(t *testing.T) {
		_, data := dataClone(t)
		gitOut(t, data, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "read", "t01-A2", "tiktok", "--views", "1250", "--at", "2026-01-07 17:05", "--data", data)
		lineWith(t, out, "warning:", `"read`, `t01-A2-tiktok"`, "push", "by", "hand:", "git", "-C", data, "push")
		if got := gitOut(t, data, "log", "-1", "--format=%s"); got != "read t01-A2-tiktok" {
			t.Fatalf("local head: %s", got)
		}
	})

	t.Run("importing the same sheet again commits nothing", func(t *testing.T) {
		_, data := dataClone(t)
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day.Add(time.Hour), "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		if !strings.Contains(out, "already imported") || strings.Contains(out, "committed") {
			t.Fatalf("import said:\n%s", out)
		}
	})

	t.Run("leaves a data folder that is not a git clone alone", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "read", "t01-A2", "tiktok", "--views", "1250", "--at", "2026-01-07 17:05", "--data", data)
		if strings.Contains(out, "committed") || strings.Contains(out, "push") {
			t.Fatalf("read said:\n%s", out)
		}
	})
}

package jev_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/jev"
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
	gitIn(t, dir, "init", "--quiet")
	if gitignore != "" {
		if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(gitignore), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("OTHER=1\nexport TYPESAFE_API_KEY=\""+fakeKey+"\" # local\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := testexec.Command(t, "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestLoadKey(t *testing.T) {
	t.Run("reads the key from an ignored, untracked .env", func(t *testing.T) {
		dir := repo(t, ".env\n")
		key, err := jev.LoadKey(filepath.Join(dir, ".env"))
		if err != nil {
			t.Fatal(err)
		}
		if key != fakeKey {
			t.Error("did not read the fake key")
		}
	})

	t.Run("refuses a .env that is not ignored", func(t *testing.T) {
		dir := repo(t, "")
		_, err := jev.LoadKey(filepath.Join(dir, ".env"))
		if err == nil || strings.Contains(err.Error(), fakeKey) || !strings.Contains(err.Error(), "not ignored") {
			t.Fatalf("err = %v; want a refusal naming the file as not ignored", err)
		}
	})

	t.Run("refuses a .env that is tracked even though ignored", func(t *testing.T) {
		dir := repo(t, ".env\n")
		gitIn(t, dir, "add", "--force", ".env")
		_, err := jev.LoadKey(filepath.Join(dir, ".env"))
		if err == nil || strings.Contains(err.Error(), fakeKey) || !strings.Contains(err.Error(), "tracked") {
			t.Fatalf("err = %v; want a refusal naming the file as tracked", err)
		}
	})

	t.Run("says the key is missing without printing the file", func(t *testing.T) {
		dir := repo(t, ".env\n")
		if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("OTHER="+fakeKey+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		_, err := jev.LoadKey(filepath.Join(dir, ".env"))
		if err == nil || strings.Contains(err.Error(), fakeKey) {
			t.Fatalf("err = %v", err)
		}
	})
}

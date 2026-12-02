package checkout_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/checkout"
	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

func envRepo(t *testing.T, gitignore, env string) string {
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
	if out, err := testexec.Command(t, "git", "-C", dir, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if gitignore != "" {
		if err := os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(gitignore), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(env), 0o600); err != nil {
		t.Fatal(err)
	}
	return filepath.Join(dir, ".env")
}

func TestLoadEnv(t *testing.T) {
	t.Run("reads the team, project, CLI and scope from an ignored .env", func(t *testing.T) {
		env := envRepo(t, ".env\n", "OTHER=1\nexport VERCEL_TEAM_ID=\"team_madeup1\" # local\nVERCEL_PROJECT_ID='prj_madeup1'\nVERCEL_CLI=/made-up/bin/vercel\nVERCEL_SCOPE=made-up-team\n")
		c, err := checkout.LoadEnv(env)
		if err != nil {
			t.Fatal(err)
		}
		if c != (checkout.Env{Team: "team_madeup1", Project: "prj_madeup1", CLI: "/made-up/bin/vercel", Scope: "made-up-team"}) || c.CLIScope() != "made-up-team" {
			t.Fatalf("read %+v", c)
		}
	})

	t.Run("the scope is the team ID unless VERCEL_SCOPE is set", func(t *testing.T) {
		if got := (checkout.Env{Team: "team_madeup1"}).CLIScope(); got != "team_madeup1" {
			t.Fatalf("scope %q", got)
		}
	})

	t.Run("names what is missing without showing any value", func(t *testing.T) {
		env := envRepo(t, ".env\n", "VERCEL_TEAM_ID=\nVERCEL_CLI=/made-up/bin/vercel\n")
		_, err := checkout.LoadEnv(env)
		if err == nil || err.Error() != "no VERCEL_TEAM_ID, VERCEL_PROJECT_ID in .env" {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("a missing .env says to copy .env.example", func(t *testing.T) {
		_, err := checkout.LoadEnv(filepath.Join(t.TempDir(), ".env"))
		if err == nil || !strings.Contains(err.Error(), ".env.example") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("refuses a .env that git tracks even though it is ignored", func(t *testing.T) {
		env := envRepo(t, ".env\n", "VERCEL_TEAM_ID=team_madeup1\nVERCEL_PROJECT_ID=p\n")
		if out, err := testexec.Command(t, "git", "-C", filepath.Dir(env), "add", "-f", ".env").CombinedOutput(); err != nil {
			t.Fatalf("git add: %v\n%s", err, out)
		}
		_, err := checkout.LoadEnv(env)
		if err == nil || !strings.Contains(err.Error(), "tracked by git") || strings.Contains(err.Error(), "team_madeup1") {
			t.Fatalf("err = %v", err)
		}
	})

	t.Run("refuses a .env that git does not ignore", func(t *testing.T) {
		env := envRepo(t, "", "VERCEL_TEAM_ID=team_madeup1\nVERCEL_PROJECT_ID=p\n")
		_, err := checkout.LoadEnv(env)
		if err == nil || !strings.Contains(err.Error(), "not ignored") || strings.Contains(err.Error(), "team_madeup1") {
			t.Fatalf("err = %v", err)
		}
	})
}

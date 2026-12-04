package lint

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

func TestCheckOnMain(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(root, ".github", "scripts", "check_on_main.sh")
	env := isolatedGit()
	for _, c := range []struct {
		name   string
		change func(t *testing.T, repo string)
		passed int
		fails  string
	}{
		{
			name: "new rules and the fixtures that test them pass both checks, as in #114",
			change: func(t *testing.T, repo string) {
				appendTo(t, repo, ".github/protected-paths.txt", "\n[darrell:contract]\nadditive:internal/madeup/pins.sum\n")
				writeIn(t, repo, "testdata/protected/made-up-pin-changed.ndjson", `{"filename": "internal/madeup/pins.sum", "status": "modified", "patch": "@@ -1 +1 @@\n-a\n+b"}`+"\n")
				writeIn(t, repo, "testdata/protected/made-up-pin-changed.labels", "darrell:contract\nneeds-darrell\n")
				replaceIn(t, repo, ".github/scripts/pr_body.py", `"Why"`, `"Reason"`)
				replaceIn(t, repo, "testdata/prbody/follows-template.json", "## Why", "## Reason")
				replaceIn(t, repo, "testdata/prbody/plain-language.json", "## Why", "## Reason")
				replaceIn(t, repo, "testdata/prbody/long-sentence.json", "## Why", "## Reason")
			},
			passed: 2,
		},
		{
			name: "a wrong fixture passes main's check and fails the pull request's own",
			change: func(t *testing.T, repo string) {
				writeIn(t, repo, "testdata/protected/made-up-wrong.ndjson", `{"filename": "justfile", "status": "modified"}`+"\n")
				writeIn(t, repo, "testdata/protected/made-up-wrong.labels", "")
			},
			passed: 1,
			fails:  "protected.py labels testdata/protected/made-up-wrong.ndjson",
		},
		{
			name: "a pull request that switches its checks off still fails main's",
			change: func(t *testing.T, repo string) {
				writeIn(t, repo, "justfile", "check:\n    @echo just check passed\n")
				writeIn(t, repo, ".env", "TOKEN=made-up\n")
				gitIn(t, env, repo, "add", "--force", ".env")
			},
			fails: "Tracked files match .gitignore",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repo := mainWithCheckTools(t, env, root)
			gitIn(t, env, repo, "switch", "--quiet", "-c", "pr")
			c.change(t, repo)
			gitIn(t, env, repo, "add", "--all")
			gitIn(t, env, repo, "commit", "--quiet", "-m", "the pull request")
			gitIn(t, env, repo, "switch", "--quiet", "main")
			writeIn(t, repo, "made-up-main-change.txt", "main moved on\n")
			gitIn(t, env, repo, "add", "--all")
			gitIn(t, env, repo, "commit", "--quiet", "-m", "main moves on")
			out, err := checkOnMain(t, env, script, repo)
			passed := strings.Count(out, "just check passed")
			if passed != c.passed || (err == nil) != (c.fails == "") || !strings.Contains(out, c.fails) {
				t.Fatalf("check_on_main.sh: %v after %d passing checks; want %d passing checks and failure %q\n%s", err, passed, c.passed, c.fails, out)
			}
		})
	}
}

func isolatedGit() []string {
	var env []string
	for _, kv := range os.Environ() {
		if k, _, _ := strings.Cut(kv, "="); k != "GIT_DIR" && k != "GIT_WORK_TREE" && k != "GIT_INDEX_FILE" {
			env = append(env, kv)
		}
	}
	return append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=Test", "GIT_COMMITTER_EMAIL=test@example.com")
}

func mainWithCheckTools(t *testing.T, env []string, root string) string {
	t.Helper()
	repo := t.TempDir()
	files := gitIn(t, env, root, "ls-files", "-z", "--", "justfile", ".golangci.yml", ".github", "internal/lint", "testdata/protected", "testdata/prbody", "AGENTS.md", ".gitignore", ":!*.go")
	for _, f := range strings.Split(strings.TrimSuffix(files, "\x00"), "\x00") {
		data, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			t.Fatal(err)
		}
		writeIn(t, repo, f, string(data))
	}
	gitIn(t, env, repo, "init", "--quiet", "-b", "main")
	gitIn(t, env, repo, "add", "--all")
	gitIn(t, env, repo, "commit", "--quiet", "-m", "main")
	return repo
}

func checkOnMain(t *testing.T, env []string, script, repo string) (string, error) {
	t.Helper()
	base := strings.TrimSpace(gitIn(t, env, repo, "rev-parse", "main"))
	head := strings.TrimSpace(gitIn(t, env, repo, "rev-parse", "pr"))
	merged := filepath.Join(t.TempDir(), "merged")
	var out bytes.Buffer
	for _, step := range [][]string{
		{"merge", base, head, merged},
		{"check", "main", base, merged},
		{"check", "pr", base, merged},
	} {
		cmd := testexec.Command(t, "bash", append([]string{script}, step...)...)
		cmd.Dir, cmd.Env = repo, env
		cmd.Stdout, cmd.Stderr = &out, &out
		if err := cmd.Run(); err != nil {
			return out.String(), err
		}
	}
	return out.String(), nil
}

func gitIn(t *testing.T, env []string, dir string, args ...string) string {
	t.Helper()
	cmd := testexec.Command(t, "git", args...)
	cmd.Dir, cmd.Env = dir, env
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return string(out)
}

func writeIn(t *testing.T, dir, rel, body string) {
	t.Helper()
	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func appendTo(t *testing.T, dir, rel, more string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	writeIn(t, dir, rel, string(data)+more)
}

func replaceIn(t *testing.T, dir, rel, old, replacement string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), old) {
		t.Fatalf("%s no longer holds %q; update this test's made-up pull request", rel, old)
	}
	writeIn(t, dir, rel, strings.ReplaceAll(string(data), old, replacement))
}

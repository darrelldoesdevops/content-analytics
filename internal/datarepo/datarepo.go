// Package datarepo commits new files in the data repo, a plain clone of
// content-analytics-data, and pushes them so GitHub holds a copy. A folder
// that is not itself a git clone, such as testdata/, is left alone; a clone
// that is not on a branch, or does not ignore store.sqlite, is refused.
package datarepo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

func Save(dir, message string, push bool, paths ...string) (string, error) {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if _, err := git(dir, "symbolic-ref", "-q", "HEAD"); err != nil {
		return "", fmt.Errorf("%s is not on a branch, so a commit there could be lost", dir)
	}
	if _, err := git(dir, "check-ignore", "-q", "store.sqlite"); err != nil {
		return "", fmt.Errorf("%s does not ignore store.sqlite, so it is not the data repo", dir)
	}
	if _, err := git(dir, append([]string{"add", "--"}, paths...)...); err != nil {
		return "", err
	}
	if _, err := git(dir, append([]string{"diff", "--cached", "--quiet", "--"}, paths...)...); err == nil {
		return "", nil
	}
	if _, err := git(dir, append([]string{"commit", "--quiet", "-m", message, "--"}, paths...)...); err != nil {
		_, _ = git(dir, append([]string{"reset", "--quiet", "--"}, paths...)...)
		return "", err
	}
	if !push {
		return fmt.Sprintf("committed %q in %s, not pushed", message, dir), nil
	}
	byHand := "git -C " + dir + " push"
	out, err := git(dir, "push", "--porcelain")
	if err != nil && strings.Contains(out, "[rejected]") {
		byHand = "git -C " + dir + " pull --rebase && " + byHand
		if _, err = git(dir, "pull", "--rebase"); err != nil {
			_, _ = git(dir, "rebase", "--abort")
		} else {
			_, err = git(dir, "push", "--porcelain")
		}
	}
	if err != nil {
		return fmt.Sprintf("warning: committed %q in %s but could not push: %v; push by hand: %s", message, dir, err, byHand), nil
	}
	return fmt.Sprintf("committed and pushed %q in %s", message, dir), nil
}

var repoEnv = []string{
	"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_PREFIX",
	"GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES",
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool {
		name, _, _ := strings.Cut(kv, "=")
		return slices.Contains(repoEnv, name)
	})
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("git %s: %s", args[0], reason(string(out), err))
	}
	return string(out), nil
}

func reason(out string, err error) string {
	last := ""
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "fatal:") || strings.HasPrefix(line, "error:") {
			return line
		}
		if line != "" && !strings.HasPrefix(line, "hint:") {
			last = line
		}
	}
	if last == "" {
		return err.Error()
	}
	return last
}

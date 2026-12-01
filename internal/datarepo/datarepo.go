// Package datarepo commits new files in the data repo, a plain clone of
// content-analytics-data, and pushes them so GitHub holds a copy. A folder
// that is not itself a git clone, such as testdata/, is left alone.
package datarepo

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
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
	if _, err := git(dir, append([]string{"add", "--"}, paths...)...); err != nil {
		return "", err
	}
	if _, err := git(dir, append([]string{"diff", "--cached", "--quiet", "--"}, paths...)...); err == nil {
		return "", nil
	}
	if _, err := git(dir, append([]string{"commit", "--quiet", "-m", message, "--"}, paths...)...); err != nil {
		return "", err
	}
	if !push {
		return fmt.Sprintf("committed %q in %s, not pushed", message, dir), nil
	}
	byHand := "git -C " + dir + " push"
	out, err := git(dir, "push", "--porcelain")
	if err != nil && strings.Contains(out, "[rejected]") && !rebasing(dir) {
		byHand = "git -C " + dir + " pull --rebase && " + byHand
		if _, err = git(dir, "pull", "--rebase"); err != nil {
			if rebasing(dir) {
				_, _ = git(dir, "rebase", "--abort")
			}
		} else {
			_, err = git(dir, "push", "--porcelain")
		}
	}
	if err != nil {
		return fmt.Sprintf("warning: committed %q in %s but could not push: %v; push by hand: %s", message, dir, err, byHand), nil
	}
	return fmt.Sprintf("committed and pushed %q in %s", message, dir), nil
}

func git(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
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

func rebasing(dir string) bool {
	for _, name := range []string{"rebase-merge", "rebase-apply"} {
		out, err := git(dir, "rev-parse", "--git-path", name)
		if err != nil {
			continue
		}
		path := strings.TrimSpace(out)
		if !filepath.IsAbs(path) {
			path = filepath.Join(dir, path)
		}
		if _, err := os.Stat(path); err == nil {
			return true
		}
	}
	return false
}

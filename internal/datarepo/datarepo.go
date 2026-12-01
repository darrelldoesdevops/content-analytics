// Package datarepo commits new files in the data repo, a plain clone of
// content-analytics-data, and pushes them so GitHub holds a copy. A folder
// that is not itself a git clone, such as testdata/, is left alone; a clone
// that is not on a branch, or does not ignore store.sqlite, is refused.
//
// Lock refuses a second ca command that writes Raw reads or rebuilds while
// one is running, naming the one that holds it. Its lock file sits in the
// clone's .git folder, so it never shows as a change; for a folder that is not
// a clone, such as a copy of testdata/, it sits in the system temp folder.
package datarepo

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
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
	if byHand, err := pushUpstream(dir); err != nil {
		return fmt.Sprintf("warning: committed %q in %s but could not push: %v; push by hand: %s", message, dir, err, byHand), nil
	}
	return fmt.Sprintf("committed and pushed %q in %s", message, dir), nil
}

func pushUpstream(dir string) (string, error) {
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
	return byHand, err
}

func PushIfAhead(dir string) (string, error) {
	if !isClone(dir) {
		return "", nil
	}
	out, err := git(dir, "rev-list", "--count", "@{upstream}..HEAD")
	if err != nil || strings.TrimSpace(out) == "0" {
		return "", nil
	}
	n := strings.TrimSpace(out)
	if byHand, err := pushUpstream(dir); err != nil {
		return fmt.Sprintf("warning: %s is %s commit(s) ahead of its remote and could not push: %v; push by hand: %s", dir, n, err, byHand), nil
	}
	return fmt.Sprintf("pushed %s earlier commit(s) in %s", n, dir), nil
}

func Uncommitted(dir string, paths ...string) ([]string, error) {
	if !isClone(dir) {
		return nil, nil
	}
	out, err := git(dir, append([]string{"status", "--porcelain", "-z", "--untracked-files=all", "--"}, paths...)...)
	if err != nil {
		return nil, err
	}
	var files []string
	entries := strings.Split(out, "\x00")
	for i := 0; i < len(entries); i++ {
		entry := entries[i]
		if len(entry) < 4 {
			continue
		}
		if entry[0] == 'R' || entry[0] == 'C' {
			i++
		}
		if entry[0] == 'D' || entry[1] == 'D' {
			continue
		}
		files = append(files, entry[3:])
	}
	return files, nil
}

func PushesToNetwork(dir string) bool {
	if !isClone(dir) {
		return false
	}
	out, err := git(dir, "remote", "-v")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(out, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		u := fields[1]
		if !strings.HasPrefix(u, "/") && !strings.HasPrefix(u, ".") && !strings.HasPrefix(u, "file://") {
			return true
		}
	}
	return false
}

func isClone(dir string) bool {
	_, err := os.Stat(filepath.Join(dir, ".git"))
	return err == nil
}

func Lock(dir, holder string) (func(), error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, ".git", "ca.lock")
	if fi, err := os.Stat(filepath.Join(dir, ".git")); err != nil || !fi.IsDir() {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, err
		}
		path = filepath.Join(os.TempDir(), fmt.Sprintf("ca-%x.lock", sha256.Sum256([]byte(abs))))
	}
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		who := "another ca command"
		if b, rerr := os.ReadFile(path); rerr == nil && len(strings.TrimSpace(string(b))) > 0 {
			who = strings.TrimSpace(string(b))
		}
		return nil, fmt.Errorf("%s is writing %s, so this command did not run; run it again when that finishes (lock: %s)", who, dir, path)
	}
	if err := f.Truncate(0); err == nil {
		_, _ = f.WriteAt([]byte(fmt.Sprintf("%s (pid %d)\n", holder, os.Getpid())), 0)
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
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

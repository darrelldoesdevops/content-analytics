// Package secretfile opens a credential file only when git ignores it and
// does not track it, so a token, key or .env can never be read from a file
// that could be committed.
package secretfile

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNotIgnored and ErrTracked are why Open refuses a file.
var (
	ErrNotIgnored = errors.New("it is not ignored by git")
	ErrTracked    = errors.New("it is tracked by git")
)

// Open opens path for reading once git, run in path's folder, ignores it and
// does not track it. A refusal wraps ErrNotIgnored or ErrTracked and names
// path, never the file's contents.
func Open(path string) (*os.File, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dir, name := filepath.Split(abs)
	if exec.Command("git", "-C", dir, "check-ignore", "-q", "--no-index", "--", name).Run() != nil {
		return nil, fmt.Errorf("refusing to read %s: %w", path, ErrNotIgnored)
	}
	tracked, err := exec.Command("git", "-C", dir, "ls-files", "--", name).Output()
	if err != nil {
		return nil, fmt.Errorf("checking whether %s is tracked: %w", path, err)
	}
	if strings.TrimSpace(string(tracked)) != "" {
		return nil, fmt.Errorf("refusing to read %s: %w", path, ErrTracked)
	}
	return os.Open(abs)
}

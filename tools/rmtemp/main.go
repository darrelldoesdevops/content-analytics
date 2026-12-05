// Command rmtemp deletes a folder that just check made for one run, read-only
// parts included. It refuses any other path: the folder must sit directly in
// the temp folder, be named just-check.*, and hold the marker file just check
// writes. It also refuses when the temp folder is /, HOME or a parent of HOME,
// letter case aside on macOS. SIGINT and SIGTERM do not stop it.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
)

const (
	prefix = "just-check."
	marker = ".made-by-just-check"
)

func main() {
	signal.Ignore(os.Interrupt, syscall.SIGTERM)
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: rmtemp DIR...")
		os.Exit(2)
	}
	var err error
	for _, dir := range os.Args[1:] {
		err = errors.Join(err, remove(dir))
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "rmtemp:", err)
		os.Exit(1)
	}
}

func remove(dir string) error {
	if err := allowed(dir); err != nil {
		return fmt.Errorf("refusing to delete %q: %w", dir, err)
	}
	if os.RemoveAll(dir) == nil {
		return nil
	}
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(path, 0o700)
		}
		return nil
	})
	return os.RemoveAll(dir)
}

func allowed(dir string) error {
	if dir == "" || !filepath.IsAbs(dir) || filepath.Clean(dir) != dir {
		return errors.New("not a clean absolute path")
	}
	home := os.Getenv("HOME")
	if home == "" || !filepath.IsAbs(home) {
		return errors.New("HOME is not set to an absolute path")
	}
	tmp := os.TempDir()
	if !filepath.IsAbs(tmp) {
		return fmt.Errorf("the temp folder %q is not an absolute path", tmp)
	}
	for _, t := range resolved(tmp) {
		for _, h := range resolved(home) {
			if within(h, t) {
				return fmt.Errorf("the temp folder %s is HOME or a parent of it", tmp)
			}
		}
	}
	if within(home, dir) {
		return errors.New("it is HOME or a parent of it")
	}
	if filepath.Dir(dir) != filepath.Clean(tmp) {
		return fmt.Errorf("not directly in the temp folder %s", tmp)
	}
	if !strings.HasPrefix(filepath.Base(dir), prefix) {
		return fmt.Errorf("its name does not start with %s", prefix)
	}
	if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
		return errors.New("not a folder")
	}
	if info, err := os.Lstat(filepath.Join(dir, marker)); err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("it holds no %s marker, so just check did not make it", marker)
	}
	return nil
}

func resolved(path string) []string {
	out := []string{filepath.Clean(path)}
	if target, err := filepath.EvalSymlinks(path); err == nil {
		out = append(out, target)
	}
	return out
}

func within(path, parent string) bool {
	if runtime.GOOS == "darwin" {
		path, parent = strings.ToLower(path), strings.ToLower(parent)
	}
	rel, err := filepath.Rel(parent, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, "../")
}

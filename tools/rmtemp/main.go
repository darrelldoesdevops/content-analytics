// Command rmtemp deletes folders that sit directly in the system temp folder,
// read-only parts included, and refuses any other path. just check calls it
// to delete its private TMPDIR when it ends.
package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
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
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if filepath.Dir(abs) != filepath.Clean(os.TempDir()) {
		return fmt.Errorf("refusing to delete %s: it is not directly in the temp folder %s", dir, os.TempDir())
	}
	if os.RemoveAll(abs) == nil {
		return nil
	}
	_ = filepath.WalkDir(abs, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(path, 0o700)
		}
		return nil
	})
	return os.RemoveAll(abs)
}

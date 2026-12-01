package pass

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/darrelldoesdevops/content-analytics/internal/atomicfile"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

// DamagedDir is where Salvage moves a left-over file that does not parse,
// under its own relative path. Nothing in data/ reads it, so the rebuild
// ignores it and no pass commits it.
const DamagedDir = "_damaged"

// Salvage sorts the archived responses an earlier run left uncommitted in
// raw/ (relative to dataDir) into those that parse and put together with the
// rest of the archive, to be recorded and committed, and those that do not,
// which it moves to DamagedDir. Temp
// files from an interrupted write are deleted: they never took a real name.
// If the data folder does not load even without the left-over files, nothing
// is moved and the error is returned.
func Salvage(dataDir string, leftovers []string) (kept, damaged []string, err error) {
	var files []string
	for _, rel := range leftovers {
		if atomicfile.IsTemp(rel) {
			_ = os.Remove(filepath.Join(dataDir, filepath.FromSlash(rel)))
			continue
		}
		files = append(files, rel)
	}
	sort.Strings(files)
	if len(files) == 0 || loads(dataDir) == nil {
		return files, nil, nil
	}

	hold := filepath.Join(dataDir, DamagedDir, ".holding")
	moveAll := func(rels []string, from, to string) error {
		for _, rel := range rels {
			if err := move(filepath.Join(from, filepath.FromSlash(rel)), filepath.Join(to, filepath.FromSlash(rel))); err != nil {
				return err
			}
		}
		return nil
	}
	if err := moveAll(files, dataDir, hold); err != nil {
		return nil, nil, err
	}
	defer func() { _ = os.RemoveAll(hold) }()
	if err := loads(dataDir); err != nil {
		if merr := moveAll(files, hold, dataDir); merr != nil {
			return nil, nil, errors.Join(err, merr)
		}
		return nil, nil, fmt.Errorf("data does not load even without the left-over files: %w", err)
	}

	pending := files
	for progress := true; progress && len(pending) > 0; {
		progress = false
		var next []string
		for _, rel := range pending {
			src, dst := filepath.Join(hold, filepath.FromSlash(rel)), filepath.Join(dataDir, filepath.FromSlash(rel))
			if err := move(src, dst); err != nil {
				return nil, nil, err
			}
			if loads(dataDir) != nil {
				if err := move(dst, src); err != nil {
					return nil, nil, err
				}
				next = append(next, rel)
				continue
			}
			kept, progress = append(kept, rel), true
		}
		pending = next
	}
	for _, rel := range pending {
		dst := filepath.Join(dataDir, DamagedDir, filepath.FromSlash(rel))
		for n := 1; exists(dst); n++ {
			dst = filepath.Join(dataDir, DamagedDir, fmt.Sprintf("%s.%d", filepath.FromSlash(rel), n))
		}
		if err := move(filepath.Join(hold, filepath.FromSlash(rel)), dst); err != nil {
			return nil, nil, err
		}
		r, _ := filepath.Rel(dataDir, dst)
		damaged = append(damaged, filepath.ToSlash(r))
	}
	return kept, damaged, nil
}

func loads(dataDir string) error {
	_, err := raw.Load(dataDir)
	return err
}

func move(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.Rename(src, dst)
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

func TestMain(m *testing.M) { testexec.Main(m) }

func TestSignalsWhileDeletingAreIgnored(t *testing.T) {
	bin := testexec.Build(t, "rmtemp", ".")
	root := t.TempDir()
	tmp, home := checkFolder(t, root, "tmp", false), checkFolder(t, root, "home", false)
	decoy := checkFolder(t, root, "decoy", true)
	dir := checkFolder(t, tmp, "just-check.sig", true)
	const files = 20000
	for i := range files {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprint(i)), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := testexec.Command(t, bin, dir)
	cmd.Env = append(os.Environ(), "TMPDIR="+tmp, "HOME="+home)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(time.Millisecond) {
		if left, err := os.ReadDir(dir); err != nil || len(left) < files {
			break
		}
		if time.Now().After(deadline) {
			_ = cmd.Process.Kill()
			t.Fatal("rmtemp never started deleting")
		}
	}
	for _, s := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM, syscall.SIGINT} {
		_ = cmd.Process.Signal(s)
	}
	if err := cmd.Wait(); err != nil {
		t.Errorf("rmtemp stopped on a signal while deleting: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("%s is still there after SIGINT, SIGTERM and SIGINT while deleting: %v", dir, err)
	}
	if _, err := os.Stat(filepath.Join(decoy, marker)); err != nil {
		t.Errorf("the decoy outside the temp folder was touched: %v", err)
	}
}

func TestHomeGuardIgnoresCaseOnMacOS(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("only macOS disks ignore case by default")
	}
	root, tmp := throwaway(t)
	if err := os.MkdirAll(filepath.Join(tmp, "home"), 0o700); err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(root, "TMP", "home")
	if _, err := os.Stat(home); err != nil {
		t.Skipf("this disk tells case apart: %v", err)
	}
	t.Setenv("HOME", home)
	arg := checkFolder(t, tmp, "just-check.case", true)
	if err := remove(arg); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Errorf("remove(%q) with HOME %s inside TMPDIR %s spelled in other case = %v; want a refusal", arg, home, tmp, err)
	}
}

func throwaway(t *testing.T) (root, tmp string) {
	t.Helper()
	root = t.TempDir()
	tmp = filepath.Join(root, "tmp")
	if err := os.MkdirAll(filepath.Join(root, "home"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(tmp, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", filepath.Join(root, "home"))
	t.Setenv("TMPDIR", tmp)
	return root, tmp
}

func checkFolder(t *testing.T, parent, name string, marked bool) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if marked {
		if err := os.WriteFile(filepath.Join(dir, marker), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestRemoveDeletesAMarkedCheckFolderWithReadOnlyParts(t *testing.T) {
	_, tmp := throwaway(t)
	dir := checkFolder(t, tmp, "just-check.a1B2c3", true)
	inner := filepath.Join(dir, "home", "go", "pkg", "mod")
	if err := os.MkdirAll(inner, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inner, "m.go"), nil, 0o444); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(inner, 0o555); err != nil {
		t.Fatal(err)
	}
	if err := remove(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("%s is still there: %v", dir, err)
	}
}

type dirs struct{ root, tmp string }

func TestRemoveRefusesWhatJustCheckDidNotMake(t *testing.T) {
	for _, c := range []struct {
		name string
		arg  func(t *testing.T, d dirs) string
	}{
		{"an empty argument", func(t *testing.T, d dirs) string {
			t.Chdir(checkFolder(t, d.tmp, "just-check.cwd", true))
			return ""
		}},
		{"a relative path", func(t *testing.T, d dirs) string {
			checkFolder(t, d.tmp, "just-check.rel", true)
			t.Chdir(d.tmp)
			return "just-check.rel"
		}},
		{".", func(t *testing.T, d dirs) string {
			t.Chdir(checkFolder(t, d.tmp, "just-check.dot", true))
			return "."
		}},
		{"..", func(t *testing.T, d dirs) string {
			t.Chdir(checkFolder(t, checkFolder(t, d.tmp, "just-check.up", true), "x", false))
			return ".."
		}},
		{"/", func(_ *testing.T, _ dirs) string { return "/" }},
		{"HOME", func(_ *testing.T, _ dirs) string { return os.Getenv("HOME") }},
		{"a parent of HOME", func(_ *testing.T, d dirs) string { return d.root }},
		{"the temp folder itself", func(_ *testing.T, d dirs) string { return d.tmp }},
		{"a folder deeper in the temp folder", func(t *testing.T, d dirs) string {
			return checkFolder(t, filepath.Join(d.tmp, "a"), "just-check.deep", true)
		}},
		{"a folder outside the temp folder", func(t *testing.T, d dirs) string {
			return checkFolder(t, d.root, "just-check.out", true)
		}},
		{"a path that climbs out with ..", func(t *testing.T, d dirs) string {
			checkFolder(t, d.root, "just-check.climb", true)
			return filepath.Join(d.tmp, "..", "just-check.climb")
		}},
		{"another tool's folder", func(t *testing.T, d dirs) string {
			return checkFolder(t, d.tmp, "other-agent-xyz", true)
		}},
		{"a mutate folder", func(t *testing.T, d dirs) string {
			return checkFolder(t, d.tmp, "mutate-123", true)
		}},
		{"a just-check folder with no marker", func(t *testing.T, d dirs) string {
			return checkFolder(t, d.tmp, "just-check.nomark", false)
		}},
		{"a link to a marked folder", func(t *testing.T, d dirs) string {
			target := checkFolder(t, d.root, "just-check.target", true)
			link := filepath.Join(d.tmp, "just-check.link")
			if err := os.Symlink(target, link); err != nil {
				t.Fatal(err)
			}
			return link
		}},
		{"TMPDIR=/", func(t *testing.T, _ dirs) string {
			t.Setenv("TMPDIR", "/")
			return "/just-check.root"
		}},
		{"TMPDIR=HOME", func(t *testing.T, _ dirs) string {
			t.Setenv("TMPDIR", os.Getenv("HOME"))
			return checkFolder(t, os.Getenv("HOME"), "just-check.home", true)
		}},
		{"TMPDIR a parent of HOME", func(t *testing.T, d dirs) string {
			t.Setenv("TMPDIR", d.root)
			return checkFolder(t, d.root, "just-check.parent", true)
		}},
		{"TMPDIR a link to HOME", func(t *testing.T, d dirs) string {
			link := filepath.Join(d.root, "homelink")
			if err := os.Symlink(os.Getenv("HOME"), link); err != nil {
				t.Fatal(err)
			}
			checkFolder(t, os.Getenv("HOME"), "just-check.viaLink", true)
			t.Setenv("TMPDIR", link)
			return filepath.Join(link, "just-check.viaLink")
		}},
		{"a relative TMPDIR", func(t *testing.T, d dirs) string {
			t.Chdir(d.root)
			t.Setenv("TMPDIR", "tmp")
			return checkFolder(t, d.tmp, "just-check.reltmp", true)
		}},
		{"no HOME", func(t *testing.T, d dirs) string {
			t.Setenv("HOME", "")
			return checkFolder(t, d.tmp, "just-check.nohome", true)
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			root, tmp := throwaway(t)
			arg := c.arg(t, dirs{root, tmp})
			before := tree(t, root)
			if err := remove(arg); err == nil || !strings.Contains(err.Error(), "refusing") {
				t.Errorf("remove(%q) = %v; want a refusal", arg, err)
			}
			if after := tree(t, root); after != before {
				t.Errorf("remove(%q) changed the throwaway folder:\nbefore:\n%s\nafter:\n%s", arg, before, after)
			}
		})
	}
}

func tree(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	if err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		b.WriteString(path + "\n")
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	return b.String()
}

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoveDeletesAReadOnlyTempFolder(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	dir, err := os.MkdirTemp("", "check-")
	if err != nil {
		t.Fatal(err)
	}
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

func TestRemoveRefusesPathsNotDirectlyInTheTempFolder(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TMPDIR", filepath.Join(root, "tmp"))
	for _, dir := range []string{
		root,
		filepath.Join(root, "tmp"),
		filepath.Join(root, "tmp", "a", "b"),
		filepath.Join(root, "tmp", "a", ".."),
		filepath.Join(root, "other"),
	} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := remove(dir); err == nil || !strings.Contains(err.Error(), "refusing") {
			t.Errorf("remove(%s) = %v; want a refusal", dir, err)
		}
		if _, err := os.Stat(dir); err != nil {
			t.Errorf("%s should stay: %v", dir, err)
		}
	}
}

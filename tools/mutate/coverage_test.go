package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSuiteRunsOnlyLinesItsTestsRan(t *testing.T) {
	profile := filepath.Join(t.TempDir(), "profile")
	if err := os.WriteFile(profile, []byte("mode: set\n"+
		"example.com/m/a.go:3.20,5.2 1 1\n"+
		"example.com/m/a.go:5.2,7.3 1 0\n"+
		"example.com/m/b.go:3.20,4.2 1 0\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &suite{blocks: map[string][]block{}}
	if err := s.read(profile); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name string
		m    mutant
		runs bool
	}{
		{"a line in a block the tests ran", mutant{pkg: "example.com/m", file: "m/a.go", line: 4, col: 5}, true},
		{"a block's first column", mutant{pkg: "example.com/m", file: "m/a.go", line: 3, col: 20}, true},
		{"a line in a block the tests never ran", mutant{pkg: "example.com/m", file: "m/a.go", line: 6, col: 1}, false},
		{"a line outside every block, such as a package-level value", mutant{pkg: "example.com/m", file: "m/a.go", line: 9, col: 1}, true},
		{"a file the tests never ran", mutant{pkg: "example.com/m", file: "m/b.go", line: 3, col: 25}, false},
		{"a file the tests do not build", mutant{pkg: "example.com/other", file: "other/a.go", line: 4, col: 5}, false},
	} {
		if got := s.runs(c.m); got != c.runs {
			t.Errorf("%s: runs = %v, want %v", c.name, got, c.runs)
		}
	}
}

func TestSuiteRefusesABadProfile(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"no positions": "mode: set\nexample.com/m/a.go:three\n",
		"no colon":     "mode: set\n3.20,5.2 1 1\n",
	} {
		profile := filepath.Join(dir, name)
		if err := os.WriteFile(profile, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := (&suite{blocks: map[string][]block{}}).read(profile); err == nil {
			t.Errorf("a profile with %s was read", name)
		}
	}
	if err := (&suite{blocks: map[string][]block{}}).read(filepath.Join(dir, "missing")); err == nil {
		t.Error("a missing profile was read")
	}
}

func TestBlockContainsItsEdgesOnly(t *testing.T) {
	b := block{startLine: 3, startCol: 5, endLine: 5, endCol: 10}
	for _, c := range []struct {
		line, col int
		in        bool
	}{
		{3, 5, true}, {3, 4, false}, {3, 99, true}, {4, 1, true}, {5, 1, true}, {5, 10, true}, {5, 11, false},
		{2, 99, false}, {6, 1, false},
	} {
		if got := b.contains(c.line, c.col); got != c.in {
			t.Errorf("contains(%d, %d) = %v, want %v", c.line, c.col, got, c.in)
		}
	}
}

func TestMutableFiles(t *testing.T) {
	for file, want := range map[string]bool{
		"internal/raw/retention.go":      true,
		"main.go":                        true,
		"internal/raw/retention_test.go": false,
		"tools/mutate/main.go":           false,
		"internal/raw/testdata/x.go":     false,
		"internal/_old/x.go":             false,
		".github/x.go":                   false,
		"internal/raw/notes.md":          false,
	} {
		if got := mutable(file); got != want {
			t.Errorf("mutable(%q) = %v, want %v", file, got, want)
		}
	}
}

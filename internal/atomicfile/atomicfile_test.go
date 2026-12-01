package atomicfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWrite(t *testing.T) {
	t.Run("a new file is written whole and never replaced", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "raw", "x.json")
		if err := WriteNew(path, []byte("one")); err != nil {
			t.Fatal(err)
		}
		if err := WriteNew(path, []byte("two")); err == nil || !strings.Contains(err.Error(), "never edited") {
			t.Fatalf("want a refusal, got %v", err)
		}
		if b, _ := os.ReadFile(path); string(b) != "one" {
			t.Fatalf("file holds %q", b)
		}
		entries, _ := os.ReadDir(filepath.Dir(path))
		if len(entries) != 1 {
			t.Fatalf("temp files left behind: %v", entries)
		}
	})

	t.Run("replace swaps the whole file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "runs.json")
		for _, s := range []string{"one", "two"} {
			if err := Replace(path, []byte(s)); err != nil {
				t.Fatal(err)
			}
		}
		if b, _ := os.ReadFile(path); string(b) != "two" {
			t.Fatalf("file holds %q", b)
		}
	})

	t.Run("temp names are recognised", func(t *testing.T) {
		if !IsTemp("raw/fake/2026-01-13/.090000-list.json.tmp-123") || IsTemp("raw/fake/2026-01-13/090000-list.json") {
			t.Fatal("IsTemp is wrong")
		}
	})
}

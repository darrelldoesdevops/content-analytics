package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func listing(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, path+" "+info.ModTime().String())
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return strings.Join(out, "\n")
}

func batchCopy(t *testing.T, edit func(string) string) string {
	t.Helper()
	b, err := os.ReadFile("../../testdata/t01/pieces.json")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(t.TempDir(), "t01-made-up-batch")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "pieces.json"), []byte(edit(string(b))), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestRegister(t *testing.T) {
	day := time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)

	t.Run("registers a Batch folder with the labels.yaml above it", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "register", "../../testdata/t01", "--data", data)
		for _, want := range []string{
			"registered 3 Pieces of t01",
			"copied raw/labels/2026-01-20/t01-20260120T170000Z-pieces.json and raw/labels/2026-01-20/t01-20260120T170000Z-labels.yaml",
		} {
			if !strings.Contains(out, want) {
				t.Fatalf("register said:\n%s", out)
			}
		}
		out = mustCa(t, day, "show", "a1", "--data", data)
		lineWith(t, out, "format", "this-vs-that")
		lineWith(t, out, "look", "talking-head")
		lineWith(t, out, "tactic", "Name", "the", "error", "message", "before", "showing", "the", "fix")
		lineWith(t, out, "t01-A1-tiktok", "https://example.com/tiktok/a1-pieces")

		out = mustCa(t, day, "show", "t01-A3", "--data", data)
		lineWith(t, out, "job", "sales")
		lineWith(t, out, "topic", "unlabelled")
		lineWith(t, out, "opening", "unlabelled")
		lineWith(t, out, "call", "to", "action", "direct-destination")
		lineWith(t, out, "t01-A3-youtube", "https://example.com/youtube/a3", "no", "publish", "time")
	})

	t.Run("a Piece never registered says so", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		out := mustCa(t, day, "show", "a2", "--data", data)
		lineWith(t, out, "t01-A2", "no", "Labels", "registered")
	})

	t.Run("a name in two Batches shows both Pieces' Labels", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, day, "register", "../../testdata/t01", "--data", data)
		dir := batchCopy(t, func(s string) string { return strings.Replace(s, `"batch": "t01"`, `"batch": "t02"`, 1) })
		mustCa(t, day.Add(time.Minute), "register", dir, "--labels", "../../testdata/labels.yaml", "--data", data)
		out := mustCa(t, day.Add(time.Minute), "show", "a1", "--data", data)
		lineWith(t, out, "t01-A1", "Labels")
		lineWith(t, out, "t02-A1", "Labels")
	})

	t.Run("a Piece left out of a later pieces.json says so", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, day, "register", "../../testdata/t01", "--data", data)
		dir := batchCopy(t, func(s string) string {
			start := strings.Index(s, `,
    {
      "name": "A3"`)
			return s[:start] + "\n  ]\n}\n"
		})
		mustCa(t, day.Add(time.Minute), "register", dir, "--labels", "../../testdata/labels.yaml", "--data", data)
		out := mustCa(t, day.Add(time.Minute), "show", "a3", "--data", data)
		lineWith(t, out, "t01-A3", "no", "Labels", "registered")
		if !strings.Contains(out, "latest pieces.json leaves it out") {
			t.Fatalf("show said:\n%s", out)
		}
	})

	t.Run("takes pieces.json and --labels directly", func(t *testing.T) {
		data := t.TempDir()
		out := mustCa(t, day, "register", "../../testdata/t01/pieces.json", "--labels", "../../testdata/labels.yaml", "--data", data)
		if !strings.Contains(out, "registered 3 Pieces of t01") {
			t.Fatalf("register said:\n%s", out)
		}
	})

	t.Run("an unknown value stops registration and leaves data unchanged", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		before := listing(t, data)
		dir := batchCopy(t, func(s string) string { return strings.Replace(s, `"curiosity"`, `"follow-for-part-2"`, 1) })
		_, err := ca(t, day.Add(time.Minute), "register", dir, "--labels", "../../testdata/labels.yaml", "--data", data)
		if err == nil {
			t.Fatal("an unknown call to action was registered")
		}
		for _, want := range []string{"A1", "call_to_action", `"follow-for-part-2"`} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%q does not name %s", err, want)
			}
		}
		if after := listing(t, data); after != before {
			t.Fatalf("data changed:\nbefore:\n%s\nafter:\n%s", before, after)
		}
	})

	t.Run("registering again after a change keeps both and uses the latest", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, day, "register", "../../testdata/t01", "--data", data)
		out := mustCa(t, day.Add(time.Hour), "register", "../../testdata/t01", "--data", data)
		if !strings.Contains(out, "already registered as raw/labels/2026-01-20/t01-20260120T170000Z-pieces.json") {
			t.Fatalf("an unchanged register said:\n%s", out)
		}
		dir := batchCopy(t, func(s string) string { return strings.Replace(s, `"talking_head"`, `"screen"`, 1) })
		mustCa(t, day.Add(2*time.Hour), "register", dir, "--labels", "../../testdata/labels.yaml", "--data", data)
		for _, rel := range []string{"t01-20260120T170000Z-pieces.json", "t01-20260120T190000Z-pieces.json"} {
			if _, err := os.Stat(filepath.Join(data, "raw", "labels", "2026-01-20", rel)); err != nil {
				t.Errorf("Raw read %s: %v", rel, err)
			}
		}
		out = mustCa(t, day.Add(2*time.Hour), "show", "a1", "--data", data)
		lineWith(t, out, "look", "screen")
	})

	t.Run("a later ca read --url replaces the pieces.json link", func(t *testing.T) {
		data := t.TempDir()
		mustCa(t, day, "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "t01", "--data", data)
		mustCa(t, day, "register", "../../testdata/t01", "--data", data)
		mustCa(t, day.Add(time.Minute), "read", "A1", "tiktok", "--views", "10", "--at", "2026-01-20 08:00", "--url", "https://example.com/tiktok/a1-reup", "--data", data)
		out := mustCa(t, day.Add(time.Minute), "show", "t01-A1-tiktok", "--data", data)
		lineWith(t, out, "t01-A1-tiktok", "https://example.com/tiktok/a1-reup")
	})

	t.Run("commits and pushes both Raw reads", func(t *testing.T) {
		bare, data := dataClone(t)
		out := mustCa(t, day, "register", "../../testdata/t01", "--data", data)
		if !strings.Contains(out, `committed and pushed "register t01" in `+data) {
			t.Fatalf("register said:\n%s", out)
		}
		got := gitOut(t, bare, "show", "--name-only", "--format=", "main")
		if got != "raw/labels/2026-01-20/t01-20260120T170000Z-labels.yaml\nraw/labels/2026-01-20/t01-20260120T170000Z-pieces.json\nstore.sql" {
			t.Fatalf("the register commit holds:\n%s", got)
		}
	})

	t.Run("needs a labels.yaml", func(t *testing.T) {
		dir := batchCopy(t, func(s string) string { return s })
		if _, err := ca(t, day, "register", dir, "--data", t.TempDir()); err == nil || !strings.Contains(err.Error(), "--labels") {
			t.Fatalf("got %v", err)
		}
	})
}

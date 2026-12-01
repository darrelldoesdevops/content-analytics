package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func instagramRepo(t *testing.T, token string) (data string) {
	t.Helper()
	_, data = dataClone(t)
	root := filepath.Dir(data)
	gitOut(t, root, "init", "--quiet")
	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(".ig-token*.json\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if token != "" {
		if err := os.WriteFile(filepath.Join(root, ".ig-token.json"), []byte(`{"access_token": "`+token+`"}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return data
}

func TestInstagramPass(t *testing.T) {
	day := time.Date(2026, 1, 13, 18, 0, 0, 0, content.Pacific)

	t.Run("with a token beside the data folder, ca pass reads Instagram and commits its responses", func(t *testing.T) {
		data := instagramRepo(t, "made-up-ig-token-1")
		out := mustCa(t, day, "pass", "--instagram-fake", "../../testdata/instagram/api", "--no-push", "--data", data)
		want := "instagram: listed 2 Posts, 2 new (instagram17900000000000001-instagram, instagram17900000000000003-instagram); 2 Check-ins due; 2 Raw reads; 2 archived responses"
		if !strings.Contains(out, want) || strings.Contains(out, "made-up-ig-token") {
			t.Fatalf("pass said:\n%s", out)
		}
		files := gitOut(t, data, "show", "--name-only", "--format=", "HEAD")
		if !strings.Contains(files, "raw/instagram/2026-01-13/180000-list.json") || !strings.Contains(files, "raw/instagram/2026-01-13/180000-read.json") {
			t.Fatalf("pass commit holds:\n%s", files)
		}
		if diff := gitOut(t, data, "show", "HEAD"); strings.Contains(diff, "made-up-ig-token") {
			t.Fatal("the commit holds a token")
		}
	})

	t.Run("a refused token skips Instagram with log in again", func(t *testing.T) {
		data := instagramRepo(t, "made-up-ig-token-1")
		out := mustCa(t, day, "pass", "--instagram-fake", "../../testdata/instagram/api-expired", "--no-push", "--data", data)
		if !strings.Contains(out, "instagram: skipped: log in to Instagram again: Instagram refused the token in ") || !strings.Contains(out, "never read") {
			t.Fatalf("pass said:\n%s", out)
		}
	})

	t.Run("with no token file there is no Instagram collector", func(t *testing.T) {
		data := instagramRepo(t, "")
		out := mustCa(t, day, "pass", "--instagram-fake", "../../testdata/instagram/api", "--no-push", "--data", data)
		if strings.Contains(out, "instagram") || !strings.Contains(out, "no collectors yet") {
			t.Fatalf("pass said:\n%s", out)
		}
	})
}

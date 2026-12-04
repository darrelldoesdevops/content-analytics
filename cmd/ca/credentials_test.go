package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func writeCredential(t *testing.T, path, body string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func folderNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

func TestCredentialsFolder(t *testing.T) {
	day := time.Date(2026, 1, 13, 18, 0, 0, 0, content.Pacific)
	const madeUpClient = `{"installed":{"client_id":"x","client_secret":"y"}}`

	t.Run("ca help names --credentials and what it holds", func(t *testing.T) {
		out := mustCa(t, day, "help")
		for _, want := range []string{"ca pass [--credentials DIR] [--no-push]", "--credentials DIR is the folder holding client_secret*.json, .yt-token.json and .ig-token.json (default: the folder holding --data)"} {
			if !strings.Contains(out, want) {
				t.Errorf("help lacks %q", want)
			}
		}
	})

	t.Run("YouTube reads its client secret and token from the --credentials folder, not beside --data", func(t *testing.T) {
		scratch := t.TempDir()
		data := filepath.Join(scratch, "data")
		creds := t.TempDir()
		writeCredential(t, filepath.Join(creds, "client_secret.json"), madeUpClient)
		out := mustCa(t, day, "pass", "--credentials", creds, "--data", data)
		if !strings.Contains(out, "youtube: skipped: log in to YouTube again: .yt-token.json is missing") {
			t.Fatalf("a pass with a client secret in --credentials and no token there:\n%s", out)
		}
		writeCredential(t, filepath.Join(creds, ".yt-token.json"), `{}`)
		out = mustCa(t, day.AddDate(0, 0, 1), "pass", "--credentials", creds, "--data", data)
		if !strings.Contains(out, "youtube: skipped: log in to YouTube again: .yt-token.json holds no refresh token") {
			t.Fatalf("a pass with a token holding no refresh token in --credentials:\n%s", out)
		}
		if got := folderNames(t, scratch); !slices.Equal(got, []string{"data"}) {
			t.Fatalf("the folder holding --data has %q, want only data", got)
		}
		if got := folderNames(t, creds); !slices.Equal(got, []string{".yt-token.json", "client_secret.json"}) {
			t.Fatalf("the --credentials folder has %q", got)
		}
	})

	t.Run("without --credentials the credential folder is the one holding --data, however --data is written", func(t *testing.T) {
		for _, row := range []struct{ cwd, data string }{
			{"", "<root>/data/"},
			{"data", "."},
			{"data/sub", ".."},
			{"", "<root>/data/sub/.."},
		} {
			t.Run("--data "+row.data, func(t *testing.T) {
				root := t.TempDir()
				if err := os.MkdirAll(filepath.Join(root, "data", "sub"), 0o755); err != nil {
					t.Fatal(err)
				}
				writeCredential(t, filepath.Join(root, "client_secret.json"), madeUpClient)
				t.Chdir(filepath.Join(root, row.cwd))
				out := mustCa(t, day, "pass", "--data", strings.ReplaceAll(row.data, "<root>", root))
				if !strings.Contains(out, "youtube: skipped: log in to YouTube again: .yt-token.json is missing") {
					t.Fatalf("a pass from %s with a client secret beside the data folder:\n%s", row.cwd, out)
				}
			})
		}
	})

	t.Run("a folder holding --data that does not exist yet means no YouTube", func(t *testing.T) {
		if out := mustCa(t, day, "pass", "--data", filepath.Join(t.TempDir(), "new", "data")); strings.Contains(out, "youtube") {
			t.Fatalf("YouTube joined a pass whose credential folder did not exist:\n%s", out)
		}
	})

	t.Run("a --credentials that links to a folder is read through the link", func(t *testing.T) {
		creds := t.TempDir()
		writeCredential(t, filepath.Join(creds, "client_secret.json"), madeUpClient)
		link := filepath.Join(t.TempDir(), "link")
		if err := os.Symlink(creds, link); err != nil {
			t.Fatal(err)
		}
		out := mustCa(t, day, "pass", "--credentials", link, "--data", filepath.Join(t.TempDir(), "data"))
		if !strings.Contains(out, "youtube: skipped: log in to YouTube again: .yt-token.json is missing") {
			t.Fatalf("a pass with --credentials a link to a folder holding a client secret:\n%s", out)
		}
	})

	t.Run("a --credentials whose name has glob characters is read as a plain folder", func(t *testing.T) {
		parent := t.TempDir()
		creds := filepath.Join(parent, "creds[1]")
		for _, dir := range []string{creds, filepath.Join(parent, "creds1")} {
			if err := os.Mkdir(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		writeCredential(t, filepath.Join(parent, "creds1", "client_secret.json"), madeUpClient)
		data := filepath.Join(t.TempDir(), "data")
		if out := mustCa(t, day, "pass", "--credentials", creds, "--data", data); strings.Contains(out, "youtube") {
			t.Fatalf("YouTube joined the pass from the folder next to --credentials:\n%s", out)
		}
		writeCredential(t, filepath.Join(creds, "client_secret.json"), madeUpClient)
		if out := mustCa(t, day.AddDate(0, 0, 1), "pass", "--credentials", creds, "--data", data); !strings.Contains(out, "youtube: skipped: log in to YouTube again: .yt-token.json is missing") {
			t.Fatalf("a pass with a client secret in --credentials %s:\n%s", creds, out)
		}
	})

	t.Run("a credential folder YouTube cannot use skips YouTube and says why", func(t *testing.T) {
		unreadable := t.TempDir()
		writeCredential(t, filepath.Join(unreadable, "client_secret.json"), madeUpClient)
		if err := os.Chmod(unreadable, 0o300); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(unreadable, 0o700) })
		two := t.TempDir()
		for _, name := range []string{"client_secret.json", "client_secret_2.json"} {
			writeCredential(t, filepath.Join(two, name), madeUpClient)
		}
		for dir, want := range map[string]string{
			unreadable: "youtube: skipped: failed: open " + unreadable + ": permission denied",
			two:        "youtube: skipped: failed: 2 files match client_secret*.json in " + two + "; keep one",
		} {
			if out := mustCa(t, day, "pass", "--credentials", dir, "--data", filepath.Join(t.TempDir(), "data")); !strings.Contains(out, want) {
				t.Errorf("want %q in:\n%s", want, out)
			}
		}
	})

	t.Run("a client secret beside --data is not read when --credentials names another folder", func(t *testing.T) {
		root := t.TempDir()
		writeCredential(t, filepath.Join(root, "client_secret.json"), madeUpClient)
		out := mustCa(t, day, "pass", "--credentials", t.TempDir(), "--data", filepath.Join(root, "data"))
		if strings.Contains(out, "youtube") {
			t.Fatalf("YouTube joined the pass from beside --data:\n%s", out)
		}
	})

	t.Run("Instagram reads its token from the --credentials folder, not beside --data", func(t *testing.T) {
		data := instagramRepo(t, "made-up-ig-token-1")
		out := mustCa(t, day, "pass", "--instagram-fake", "../../testdata/instagram/api", "--credentials", t.TempDir(), "--no-push", "--data", data)
		if strings.Contains(out, "instagram") {
			t.Fatalf("Instagram joined the pass from beside --data:\n%s", out)
		}

		data = instagramRepo(t, "")
		creds := filepath.Dir(instagramRepo(t, "made-up-ig-token-1"))
		before := folderNames(t, filepath.Dir(data))
		out = mustCa(t, day, "pass", "--instagram-fake", "../../testdata/instagram/api", "--credentials", creds, "--no-push", "--data", data)
		if !strings.Contains(out, "instagram: listed 2 Posts, 2 new") || strings.Contains(out, "made-up-ig-token") {
			t.Fatalf("a pass with the token in --credentials:\n%s", out)
		}
		if after := folderNames(t, filepath.Dir(data)); !slices.Equal(before, after) {
			t.Fatalf("the folder holding --data went from %q to %q", before, after)
		}
	})

	for name, credentials := range map[string]func(t *testing.T) string{
		"a --credentials folder that does not exist": func(t *testing.T) string { return filepath.Join(t.TempDir(), "missing") },
		"a --credentials that is a file": func(t *testing.T) string {
			p := filepath.Join(t.TempDir(), "file")
			writeCredential(t, p, "")
			return p
		},
	} {
		t.Run(name+" stops the pass before it writes", func(t *testing.T) {
			data := filepath.Join(t.TempDir(), "data")
			dir := credentials(t)
			out, err := ca(t, day, "pass", "--credentials", dir, "--data", data)
			if want := fmt.Sprintf("invalid value %q for flag -credentials: not a folder", dir); err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("pass: %v\n%s", err, out)
			}
			if _, err := os.Stat(data); !os.IsNotExist(err) {
				t.Fatalf("the pass made %s (%v)", data, err)
			}
		})
	}
}

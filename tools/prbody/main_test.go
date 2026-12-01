package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runPRBody(args ...string) (string, error) {
	var out bytes.Buffer
	err := run(args, &out)
	return out.String(), err
}

func mustPRBody(t *testing.T, args ...string) string {
	t.Helper()
	out, err := runPRBody(args...)
	if err != nil {
		t.Fatalf("prbody %s: %v", strings.Join(args, " "), err)
	}
	return out
}

func eventFile(t *testing.T, pr any) string {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"action": "edited", "pull_request": pr})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "event.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPRBody(t *testing.T) {
	good := "## Why\nx\n\n## What changed\nx\n\n## Verification\n```\n$ ca show t01\nok\n```\n"
	fixture := func(name string) string { return filepath.Join("..", "..", "testdata", "prbody", name) }

	t.Run("passes a body that follows the template", func(t *testing.T) {
		out := mustPRBody(t, "--event", fixture("follows-template.json"))
		if !strings.Contains(out, "follows") {
			t.Errorf("output:\n%s", out)
		}
	})

	t.Run("fails a body that says only just check passed and names each problem", func(t *testing.T) {
		_, err := runPRBody("--event", fixture("just-check-passed.json"))
		if err == nil {
			t.Fatal("passed")
		}
		for _, want := range []string{"missing ## Why", "missing ## What changed", "no fenced code block"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error lacks %q:\n%v", want, err)
			}
		}
	})

	t.Run("treats a null body as empty and fails it", func(t *testing.T) {
		_, err := runPRBody("--event", eventFile(t, map[string]any{"body": nil}))
		if err == nil || !strings.Contains(err.Error(), "missing ## Why") {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("takes a shell-looking body as plain text", func(t *testing.T) {
		body := good + "\n$(touch pwned) `rm -rf /` \"; exit 0\n"
		mustPRBody(t, "--event", eventFile(t, map[string]any{"body": body}))
	})

	t.Run("rejects a payload with no pull request", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "push.json")
		if err := os.WriteFile(path, []byte(`{"ref":"refs/heads/main"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := runPRBody("--event", path); err == nil || !strings.Contains(err.Error(), "not a pull_request") {
			t.Errorf("err = %v", err)
		}
	})

	t.Run("reads a body file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "body.md")
		if err := os.WriteFile(path, []byte(good), 0o644); err != nil {
			t.Fatal(err)
		}
		mustPRBody(t, "--body", path)
	})

	t.Run("needs exactly one source", func(t *testing.T) {
		if _, err := runPRBody(); err == nil {
			t.Error("passed with no source")
		}
		if _, err := runPRBody("--event", "a", "--body", "b"); err == nil {
			t.Error("passed with two sources")
		}
	})
}

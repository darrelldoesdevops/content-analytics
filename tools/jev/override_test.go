package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

const fakeGH = `#!/usr/bin/env bash
set -euo pipefail
method=GET endpoint= filter=
while [ $# -gt 0 ]; do
  case "$1" in
    -X) method=$2; shift ;;
    --jq) filter=$2; shift ;;
    repos/*) endpoint=$1 ;;
  esac
  shift
done
echo "$method $endpoint" >> "$FAKE_DIR/calls"
[ "$method" = GET ] || exit 0
case "$endpoint" in
  */labels) file=labels.json ;;
  */events) file=events.json ;;
  */actions/runs*) file=runs.json ;;
  *) echo "fake gh: unknown endpoint $endpoint" >&2; exit 1 ;;
esac
jq -r "$filter" < "$FAKE_DIR/$file"
`

type labelRun struct {
	action, attempt string
	labeled         bool
	labeledAt       string
	noRuns          bool
}

func runLabelStep(t *testing.T, c labelRun) (output, calls string) {
	t.Helper()
	if !testexec.Available("bash") {
		t.Fatal("bash is not on PATH")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	write := func(name, text string, mode os.FileMode) {
		t.Helper()
		if err := os.WriteFile(name, []byte(text), mode); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(bin, "gh"), fakeGH, 0o755)
	labels, events := `[{"name":"ready"}]`, `[{"event":"labeled","label":{"name":"ready"},"created_at":"2026-12-01T09:00:00Z"}]`
	if c.labeled {
		labels = `[{"name":"ready"},{"name":"jev-override"}]`
		events = `[{"event":"labeled","label":{"name":"jev-override"},"created_at":"2026-12-01T08:00:00Z"},` +
			`{"event":"unlabeled","label":{"name":"jev-override"},"created_at":"2026-12-01T08:30:00Z"},` +
			`{"event":"labeled","label":{"name":"jev-override"},"created_at":"` + c.labeledAt + `"}]`
	}
	write(filepath.Join(dir, "labels.json"), labels, 0o644)
	write(filepath.Join(dir, "events.json"), events, 0o644)
	runs := `{"workflow_runs":[{"created_at":"2026-12-02T10:05:00Z"},{"created_at":"2026-12-02T10:00:00Z"},{"created_at":"2026-12-02T10:01:00Z"}]}`
	if c.noRuns {
		runs = `{"workflow_runs":[]}`
	}
	write(filepath.Join(dir, "runs.json"), runs, 0o644)
	out := filepath.Join(dir, "github_output")
	write(out, "", 0o644)
	cmd := testexec.Command(t, "bash", filepath.Join("..", "..", ".github", "scripts", "jev_override.sh"))
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "FAKE_DIR="+dir, "GITHUB_OUTPUT="+out,
		"REPO=o/r", "PR=7", "HEAD=abc123", "ACTION="+c.action, "ATTEMPT="+c.attempt)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("jev_override.sh: %v\n%s", err, b)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	called, _ := os.ReadFile(filepath.Join(dir, "calls"))
	return strings.TrimSpace(string(got)), string(called)
}

func TestOverrideLabel(t *testing.T) {
	const deleted = "DELETE repos/o/r/issues/7/labels/jev-override"
	for _, c := range []struct {
		name string
		run  labelRun
		want string
	}{
		{"new commits remove the label", labelRun{action: "synchronize", attempt: "1", labeled: true, labeledAt: "2026-12-02T09:00:00Z"}, "removed=true"},
		{"a re-run after new commits keeps it", labelRun{action: "synchronize", attempt: "2", labeled: true, labeledAt: "2026-12-02T11:00:00Z"}, "override=true"},
		{"an edit after a push does not carry an older label onto the new commits", labelRun{action: "edited", attempt: "1", labeled: true, labeledAt: "2026-12-02T09:59:00Z"}, "removed=true"},
		{"an edit keeps a label set after the head commit arrived", labelRun{action: "edited", attempt: "1", labeled: true, labeledAt: "2026-12-02T10:30:00Z"}, "override=true"},
		{"the head arrived with its first run, not its latest", labelRun{action: "edited", attempt: "1", labeled: true, labeledAt: "2026-12-02T10:02:00Z"}, "override=true"},
		{"an edit that finds no run for the head removes the label", labelRun{action: "edited", attempt: "1", labeled: true, labeledAt: "2026-12-02T10:30:00Z", noRuns: true}, "removed=true"},
		{"a re-run of an edit keeps a label set after the head commit arrived", labelRun{action: "edited", attempt: "2", labeled: true, labeledAt: "2026-12-02T10:30:00Z"}, "override=true"},
		{"an edit with no label does nothing", labelRun{action: "edited", attempt: "1", labeled: false, labeledAt: ""}, ""},
		{"a reopened pull request keeps the label", labelRun{action: "reopened", attempt: "1", labeled: true, labeledAt: "2026-12-01T07:00:00Z"}, "override=true"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, calls := runLabelStep(t, c.run)
			if got != c.want {
				t.Errorf("output %q, want %q\ncalls:\n%s", got, c.want, calls)
			}
			if removed := strings.Contains(calls, deleted); removed != (c.want == "removed=true") {
				t.Errorf("deleted the label: %v, want %v\ncalls:\n%s", removed, c.want == "removed=true", calls)
			}
		})
	}
}

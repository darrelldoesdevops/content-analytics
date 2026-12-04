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
  */runs*) file=runs.json ;;
  *) echo "fake gh: unknown endpoint $endpoint" >&2; exit 1 ;;
esac
jq -r "$filter" < "$FAKE_DIR/$file"
`

type jevRun struct{ title, at string }

func runLabelStep(t *testing.T, labeledAt string, runs []jevRun) (output, calls string) {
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
	labels, events := `[{"name":"ready"}]`, `[{"event":"labeled","label":{"name":"ready"},"created_at":"2026-12-02T23:00:00Z"}]`
	if labeledAt != "" {
		labels = `[{"name":"ready"},{"name":"jev-override"}]`
		events = `[{"event":"labeled","label":{"name":"jev-override"},"created_at":"2026-12-02T08:00:00Z"},` +
			`{"event":"unlabeled","label":{"name":"jev-override"},"created_at":"2026-12-02T08:30:00Z"},` +
			`{"event":"labeled","label":{"name":"ready"},"created_at":"2026-12-02T23:00:00Z"},` +
			`{"event":"labeled","label":{"name":"jev-override"},"created_at":"` + labeledAt + `"}]`
	}
	write(filepath.Join(dir, "labels.json"), labels, 0o644)
	write(filepath.Join(dir, "events.json"), events, 0o644)
	var list []string
	for _, r := range runs {
		list = append(list, `{"display_title":"`+r.title+`","created_at":"2026-12-02T`+r.at+`:00Z"}`)
	}
	write(filepath.Join(dir, "runs.json"), `{"workflow_runs":[`+strings.Join(list, ",")+`]}`, 0o644)
	out := filepath.Join(dir, "github_output")
	write(out, "", 0o644)
	cmd := testexec.Command(t, "bash", "override.sh")
	cmd.Env = append(os.Environ(), "PATH="+bin+":"+os.Getenv("PATH"), "FAKE_DIR="+dir, "GITHUB_OUTPUT="+out,
		"REPO=o/r", "PR=7", "HEAD=abc123")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("override.sh: %v\n%s", err, b)
	}
	got, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	called, _ := os.ReadFile(filepath.Join(dir, "calls"))
	return strings.TrimSpace(string(got)), string(called)
}

func TestOverrideLabel(t *testing.T) {
	const (
		deleted = "DELETE repos/o/r/issues/7/labels/jev-override"
		listed  = "GET repos/o/r/actions/workflows/jev.yml/runs?head_sha=abc123&event=pull_request&per_page=100"
	)
	sync, opened, reopened, edited := "jev synchronize #7", "jev opened #7", "jev reopened #7", "jev edited #7"
	for _, c := range []struct {
		name      string
		labeledAt string
		runs      []jevRun
		want      string
	}{
		{"new commits remove an older label, on any attempt of any run", "2026-12-02T09:00:00Z", []jevRun{{sync, "10:00"}}, "removed=true"},
		{"a label set after the head commit arrived is kept, on a re-run or an edit", "2026-12-02T10:30:00Z", []jevRun{{sync, "10:00"}, {edited, "10:40"}}, "override=true"},
		{"an edit that cancelled the push run removes an older label", "2026-12-02T09:59:00Z", []jevRun{{sync, "10:00"}, {edited, "10:01"}}, "removed=true"},
		{"a force-push back to an older commit counts from its latest push", "2026-12-02T11:00:00Z", []jevRun{{sync, "12:00"}, {sync, "10:00"}, {edited, "12:01"}}, "removed=true"},
		{"a reopen needs the label set again", "2026-12-02T11:00:00Z", []jevRun{{sync, "10:00"}, {reopened, "12:00"}}, "removed=true"},
		{"the opening run counts as the head's arrival", "2026-12-02T10:30:00Z", []jevRun{{opened, "10:00"}}, "override=true"},
		{"runs for other pull requests, edits and old run names do not count", "2026-12-02T10:30:00Z",
			[]jevRun{{"jev synchronize #8", "10:00"}, {"jev synchronize #70", "10:00"}, {edited, "10:00"}, {"Add a thing", "10:00"}}, "removed=true"},
		{"no run for the head removes the label", "2026-12-02T10:30:00Z", nil, "removed=true"},
		{"a label set in the same second as the push is removed", "2026-12-02T10:00:00Z", []jevRun{{sync, "10:00"}}, "removed=true"},
		{"no label does nothing", "", []jevRun{{sync, "10:00"}}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, calls := runLabelStep(t, c.labeledAt, c.runs)
			if got != c.want {
				t.Errorf("output %q, want %q\ncalls:\n%s", got, c.want, calls)
			}
			if removed := strings.Contains(calls, deleted); removed != (c.want == "removed=true") {
				t.Errorf("deleted the label: %v, want %v\ncalls:\n%s", removed, c.want == "removed=true", calls)
			}
			if c.want != "" && !strings.Contains(calls, listed) {
				t.Errorf("did not list the jev runs for the head commit:\n%s", calls)
			}
		})
	}
}

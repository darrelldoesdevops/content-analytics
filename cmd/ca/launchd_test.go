package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

func TestLaunchAgent(t *testing.T) {
	if !testexec.Available("plutil") {
		t.Skip("plutil is macOS only")
	}
	template := "../../launchd/com.darrelldoesdevops.content-analytics.pass.plist"
	if out, err := testexec.Command(t, "plutil", "-lint", template).CombinedOutput(); err != nil {
		t.Fatalf("plutil -lint: %v\n%s", err, out)
	}

	rendered := filepath.Join(t.TempDir(), "agent.plist")
	if out, err := testexec.Command(t, "bash", "../../launchd/install.sh", "render", rendered).CombinedOutput(); err != nil {
		t.Fatalf("install.sh render: %v\n%s", err, out)
	}
	b, err := testexec.Command(t, "plutil", "-convert", "json", "-o", "-", rendered).Output()
	if err != nil {
		t.Fatal(err)
	}
	var agent struct {
		Label                  string
		ProgramArguments       []string
		RunAtLoad              bool
		LimitLoadToSessionType string
		WorkingDirectory       string
		StandardOutPath        string
		StandardErrorPath      string
		StartCalendarInterval  []map[string]int
	}
	if err := json.Unmarshal(b, &agent); err != nil {
		t.Fatal(err)
	}
	args := agent.ProgramArguments
	if len(args) < 4 || args[0] != "/usr/bin/caffeinate" || args[1] != "-i" || !slices.Contains(args, "pass") {
		t.Errorf("the pass must run under caffeinate -i: %q", args)
	}
	for _, v := range append(args, agent.WorkingDirectory, agent.StandardOutPath, agent.StandardErrorPath) {
		if v == "" || strings.Contains(v, "__") {
			t.Errorf("render left a placeholder or blank: %q", v)
		}
	}
	if !agent.RunAtLoad || len(agent.StartCalendarInterval) < 2 || agent.LimitLoadToSessionType != "Aqua" {
		t.Errorf("catch-up needs RunAtLoad and extra slots in the Aqua session: %+v", agent)
	}
}

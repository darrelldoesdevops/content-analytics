package main

import (
	"flag"
	"strings"
	"testing"
	"time"
)

func TestCommandsRegisterThemselves(t *testing.T) {
	t.Run("a command added from its own file runs and is in the usage beside the others", func(t *testing.T) {
		was := usage
		t.Cleanup(func() { usage = was; delete(commands, "made-up") })
		var got []string
		addCommand("made-up", "ca made-up <thing>", "made-up answers in tests only", func(fs *flag.FlagSet, data *string, args []string, out *printer, _ func() time.Time) error {
			pos, err := parse(fs, args, 1)
			if err == nil {
				got = append(got, pos[0], *data)
				out.printf("made up %s\n", pos[0])
			}
			return err
		})
		out, err := ca(t, time.Now(), "made-up", "thing", "--data", "elsewhere")
		if err != nil || out != "made up thing\n" || strings.Join(got, " ") != "thing elsewhere" {
			t.Fatalf("ca made-up: %q %v, ran with %q", out, err, got)
		}
		help := mustCa(t, time.Now(), "help")
		synopsis, rest, _ := strings.Cut(help, "\nevery command takes")
		if !strings.HasSuffix(synopsis, "\n  ca made-up <thing>") {
			t.Errorf("the synopsis should end with the added command:\n%s", help)
		}
		if !strings.Contains(rest, "\nmade-up answers in tests only\nlaunchd/install.sh") {
			t.Errorf("the note should come before the launchd line:\n%s", help)
		}
	})

	t.Run("an unknown command gets the usage", func(t *testing.T) {
		if _, err := ca(t, time.Now(), "made-up-and-unknown"); err == nil || !strings.HasPrefix(err.Error(), "usage:") {
			t.Fatalf("want the usage, got %v", err)
		}
	})
}

package main

import (
	"flag"
	"strings"
	"testing"
	"time"
)

func TestCommandsRegisterThemselves(t *testing.T) {
	t.Run("a command added from its own file runs and takes its place in the usage", func(t *testing.T) {
		was := usage
		t.Cleanup(func() { delete(commands, "made-up"); usage = usageText() })
		var got []string
		addCommand("made-up", command{
			synopsis: "ca made-up <thing>",
			note:     "made-up answers in tests only",
			line:     105,
			noteLine: 55,
			run: func(fs *flag.FlagSet, data *string, args []string, out *printer, _ func() time.Time) error {
				pos, err := parse(fs, args, 1)
				if err == nil {
					got = append(got, pos[0], *data)
					out.printf("made up %s\n", pos[0])
				}
				return err
			},
		})
		out, err := ca(t, time.Now(), "made-up", "thing", "--data", "elsewhere")
		if err != nil || out != "made up thing\n" || strings.Join(got, " ") != "thing elsewhere" {
			t.Fatalf("ca made-up: %q %v, ran with %q", out, err, got)
		}
		help := mustCa(t, time.Now(), "help")
		if !strings.Contains(help, "\n  ca show [batch|piece|post]\n  ca made-up <thing>\n  ca serve [--port N]\n") {
			t.Errorf("the synopsis should sit between show and serve:\n%s", help)
		}
		if !strings.Contains(help, "the ca read command to fill in\nmade-up answers in tests only\nserve answers") {
			t.Errorf("the note should sit between due's and serve's:\n%s", help)
		}
		if strings.Replace(strings.Replace(help, "  ca made-up <thing>\n", "", 1), "made-up answers in tests only\n", "", 1) != was+"\n" {
			t.Errorf("adding a command changed the rest of the usage:\n%s", help)
		}
	})

	t.Run("an unknown command gets the usage", func(t *testing.T) {
		if _, err := ca(t, time.Now(), "made-up-and-unknown"); err == nil || !strings.HasPrefix(err.Error(), "usage:") {
			t.Fatalf("want the usage, got %v", err)
		}
	})
}

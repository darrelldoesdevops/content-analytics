package main

import (
	"errors"
	"flag"
	"strings"
	"time"
)

type command func(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error

var commands = map[string]command{}

func addCommand(name, synopsis, note string, run command) {
	commands[name] = run
	usage = strings.Replace(usage, "\nevery command takes", "\n  "+synopsis+"\nevery command takes", 1)
	if note != "" {
		usage = strings.Replace(usage, "\nlaunchd/install.sh", "\n"+note+"\nlaunchd/install.sh", 1)
	}
}

func registered(name string, fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
	run, ok := commands[name]
	if !ok {
		return errors.New(usage)
	}
	return run(fs, data, args, out, now)
}

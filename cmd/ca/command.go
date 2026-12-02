package main

import (
	"cmp"
	"flag"
	"maps"
	"slices"
	"strings"
	"time"
)

type command struct {
	synopsis string
	note     string
	line     int
	noteLine int
	run      func(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error
}

var commands = map[string]command{}

var usageTail string

var usage = usageText()

const usageEvery = `every command takes --data DIR (default "data"); times are RFC 3339 or "YYYY-MM-DD HH:MM" Pacific
store.sqlite is the record: pass, import-sheet, read, register and link insert rows, recompute, write DIR/store.sql and, when DIR is a git clone, commit it with the archived files and push; --no-push only commits`

const usageLaunchd = "launchd/install.sh installs the LaunchAgent that starts pass every day; launchd/install.sh remove removes it"

func addCommand(name string, c command) {
	commands[name] = c
	usage = usageText()
}

func usageText() string {
	lines := []string{"usage:"}
	for _, name := range inOrder(func(c command) int { return c.line }) {
		lines = append(lines, "  "+commands[name].synopsis)
	}
	lines = append(lines, usageEvery)
	for _, name := range inOrder(func(c command) int { return c.noteLine }) {
		if note := commands[name].note; note != "" {
			lines = append(lines, note)
		}
	}
	lines = append(lines, usageLaunchd)
	return strings.Join(lines, "\n") + usageTail
}

func inOrder(key func(command) int) []string {
	names := slices.Sorted(maps.Keys(commands))
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(key(commands[a]), key(commands[b])) })
	return names
}

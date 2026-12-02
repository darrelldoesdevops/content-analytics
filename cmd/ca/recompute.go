package main

import (
	"flag"
	"time"
)

func init() {
	addCommand("recompute", command{
		synopsis: "ca recompute [--no-push]",
		note:     "recompute works out observations, Baselines, Multiples and Check-in status again after a fix by SQL, then commits store.sql like any write",
		line:     70,
		noteLine: 10,
		run:      runRecompute,
	})
}

func runRecompute(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
	noPush := fs.Bool("no-push", false, "commit store.sql in --data but do not push it")
	if _, err := parse(fs, args, 0); err != nil {
		return err
	}
	return locked(*data, "recompute", func() error { return recompute(out, *data, !*noPush, now()) })
}

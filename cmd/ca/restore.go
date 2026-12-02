package main

import (
	"flag"
	"time"
)

func init() {
	addCommand("restore", command{
		synopsis: "ca restore [--force]",
		note:     "restore makes store.sqlite from store.sql; rebuild imports the archive under DIR/raw/ into a new store (the one-time import, and the second recovery path)",
		line:     80,
		noteLine: 20,
		run:      runRestore,
	})
}

func runRestore(fs *flag.FlagSet, data *string, args []string, out *printer, _ func() time.Time) error {
	force := fs.Bool("force", false, "restore even when store.sqlite holds rows store.sql lacks")
	if _, err := parse(fs, args, 0); err != nil {
		return err
	}
	return locked(*data, "restore", func() error { return restore(out, *data, *force) })
}

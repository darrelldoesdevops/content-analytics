package main

import (
	"flag"
	"time"
)

func init() {
	addCommand("rebuild", command{
		synopsis: "ca rebuild [--force] [--no-push]",
		line:     90,
		run:      runRebuild,
	})
}

func runRebuild(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
	force := fs.Bool("force", false, "replace a store that already holds the record")
	noPush := fs.Bool("no-push", false, "commit store.sql in --data but do not push it")
	if _, err := parse(fs, args, 0); err != nil {
		return err
	}
	return locked(*data, "rebuild", func() error { return rebuildFromArchive(out, *data, *force, !*noPush, now()) })
}

package main

import (
	"flag"
	"time"
)

func init() {
	addCommand("read", command{
		synopsis: "ca read <piece> <platform> --views N [--likes N ...] [--at TIME] [--through YYYY-MM-DD] [--source manual|studio_export|api] [--published-at TIME] [--url LINK] [--replaces RAW-PATH] [--no-push]",
		line:     30,
		run: func(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
			return read(fs, data, args, out, now())
		},
	})
}

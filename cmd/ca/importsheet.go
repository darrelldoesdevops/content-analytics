package main

import (
	"flag"
	"time"
)

func init() {
	addCommand("import-sheet", command{
		synopsis: "ca import-sheet <sheet.csv> --batch <batch> [--no-push]",
		line:     20,
		run: func(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
			return importSheet(fs, data, args, out, now())
		},
	})
}

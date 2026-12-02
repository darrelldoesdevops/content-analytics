package main

import (
	"flag"
	"strings"
	"time"
)

func init() {
	addCommand("show", command{
		synopsis: "ca show [batch|piece|post]",
		line:     100,
		run:      runShow,
	})
}

func runShow(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
	pos, err := parseInterspersed(fs, args, 1)
	if err != nil {
		return err
	}
	return show(out, *data, strings.Join(pos, ""), now())
}

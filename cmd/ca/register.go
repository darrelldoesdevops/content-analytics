package main

import (
	"flag"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func init() {
	addCommand("register", command{
		synopsis: "ca register <batch folder|pieces.json> [--labels labels.yaml] [--no-push]",
		line:     50,
		run: func(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
			return register(fs, data, args, out, now())
		},
	})
}

func register(fs *flag.FlagSet, data *string, args []string, out *printer, now time.Time) error {
	labels := fs.String("labels", "", "the content creation repo's labels.yaml (default: the nearest one above the Batch folder)")
	noPush := fs.Bool("no-push", false, noPushUsage)
	pos, err := parse(fs, args, 1)
	if err != nil {
		return err
	}
	pieces := pos[0]
	if info, err := os.Stat(pieces); err == nil && info.IsDir() {
		pieces = filepath.Join(pieces, "pieces.json")
	}
	if *labels == "" {
		if *labels, err = findLabels(filepath.Dir(pieces)); err != nil {
			return err
		}
	}
	return locked(*data, "register", func() error { return registerLocked(*data, pieces, *labels, !*noPush, out, now) })
}

func registerLocked(data, pieces, labels string, push bool, out *printer, now time.Time) error {
	r, err := raw.Register(data, pieces, labels, now)
	if err != nil {
		return err
	}
	if r.Copied {
		out.printf("registered %d Pieces of %s: copied %s and %s\n", r.Pieces, r.Batch, r.PiecesPath, r.LabelsPath)
	} else {
		out.printf("%s is already registered as %s and %s, with these %d Pieces\n", r.Batch, r.PiecesPath, r.LabelsPath, r.Pieces)
	}
	var archived []string
	if r.Copied {
		archived = []string{r.LabelsPath, r.PiecesPath}
	}
	if err := record(out, data, push, "register "+r.Batch, now, archived...); err != nil {
		return err
	}
	set, err := loadRecord(data)
	if err != nil {
		return err
	}
	showTakeovers(out, set, r.Batch)
	return nil
}

func showTakeovers(out *printer, set raw.Set, batch string) {
	ours := map[content.PostID]bool{}
	for _, p := range set.Posts {
		ours[p.ID] = p.Batch == batch
	}
	for _, from := range slices.Sorted(maps.Keys(set.TakenOver)) {
		if to := set.TakenOver[from]; ours[to] {
			out.printf("%s takes over %s, a history Batch's Post, with its publish time and reads\n", to, from)
		}
	}
	for _, p := range set.Posts {
		if !ours[p.ID] || p.URL == "" {
			continue
		}
		for _, q := range set.Posts {
			if q.Batch != batch && q.Platform == p.Platform && q.URL != "" && raw.LinkKey(q.URL) == raw.LinkKey(p.URL) {
				out.printf("note: %s and %s in Batch %s share %s; only a history Batch's Post is taken over\n", p.ID, q.ID, q.Batch, p.URL)
			}
		}
	}
}

func findLabels(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := abs; ; d = filepath.Dir(d) {
		path := filepath.Join(d, "labels.yaml")
		if _, err := os.Stat(path); err == nil {
			return path, nil
		}
		if filepath.Dir(d) == d {
			return "", fmt.Errorf("no labels.yaml in %s or any folder above it; give --labels", dir)
		}
	}
}

func showLabels(out *printer, l store.LabelRow) error {
	if !l.Registered {
		out.printf("\n%s  no Labels registered (its Batch was never registered, or its latest pieces.json leaves it out)\n", l.Piece)
		return nil
	}
	out.printf("\n%s Labels\n", l.Piece)
	tw := tabwriter.NewWriter(out.w, 0, 0, 2, ' ', 0)
	table := &printer{w: tw}
	for _, d := range content.Dimensions {
		value, ok := l.Labels[d]
		if !ok {
			value = "unlabelled"
		}
		table.printf("  %s\t%s\n", strings.ReplaceAll(string(d), "_", " "), value)
	}
	tactic := l.Tactic
	if tactic == "" {
		tactic = "—"
	}
	table.printf("  tactic\t%s\n", tactic)
	return flush(tw, table)
}

// Package raw reads and writes Raw reads under data/raw/<source>/<YYYY-MM-DD>/:
// batch sheets in sheet/ as <batch>-<HHMMSS>.csv, numbers typed by hand in
// manual/ as one JSON file per entry, and each registered Batch's pieces.json
// with the labels.yaml it was checked against in labels/, and what a collector
// returned in the folder named after its source, read by the Parser
// registered for it.
package raw

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
)

type Read struct {
	Path        string
	Post        content.PostID
	ReadAt      time.Time
	AsOf        time.Time
	Kind        content.Kind
	Source      content.Source
	PublishedAt *time.Time
	URL         string
	EnteredAt   *time.Time
	Replaces    string
	Numbers     content.Numbers
}

type Set struct {
	Posts  []content.Post
	Reads  []Read
	Labels []PieceLabels
	Totals []AccountTotal
	Runs   []runs.Record
}

var namePattern = regexp.MustCompile(`^[A-Za-z0-9]+$`)

func checkName(what, s string) error {
	if !namePattern.MatchString(s) {
		return fmt.Errorf("%s %q must be letters and digits only", what, s)
	}
	return nil
}

type rawFile struct {
	rel    string
	source string
	date   string
}

func Load(dataDir string) (Set, error) {
	files, err := list(dataDir)
	if err != nil {
		return Set{}, err
	}
	var set Set
	var registered [][]PieceLabels
	latest := map[string]int{}
	var collected Collected
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(dataDir, f.rel))
		if err != nil {
			return Set{}, err
		}
		switch {
		case f.source == "sheet" && strings.HasSuffix(f.rel, ".csv"):
			batch, _, _ := strings.Cut(strings.TrimSuffix(filepath.Base(f.rel), ".csv"), "-")
			s, err := ParseSheet(b, batch, f.rel)
			if err != nil {
				return Set{}, err
			}
			set.Posts = append(set.Posts, s.Posts...)
			set.Reads = append(set.Reads, s.Reads...)
		case f.source == "manual" && strings.HasSuffix(f.rel, ".json"):
			r, err := ParseManual(b, f.rel)
			if err != nil {
				return Set{}, err
			}
			set.Reads = append(set.Reads, r)
		case f.source == "labels" && strings.HasSuffix(f.rel, labelsSuffix):
		case f.source == "labels" && strings.HasSuffix(f.rel, piecesSuffix):
			pieces, err := loadPieces(dataDir, f, b)
			if err != nil {
				return Set{}, err
			}
			latest[pieces[0].Batch] = len(registered)
			registered = append(registered, pieces)
		case f.source == "sheet" || f.source == "manual" || f.source == "labels":
			return Set{}, fmt.Errorf("%s: no reader for this Raw read", f.rel)
		default:
			c, err := Parse(f.source, b, f.rel)
			if err != nil {
				return Set{}, err
			}
			collected.Listed = append(collected.Listed, c.Listed...)
			collected.Reads = append(collected.Reads, c.Reads...)
			set.Totals = append(set.Totals, c.Totals...)
		}
	}
	for _, i := range latest {
		set.Labels = append(set.Labels, registered[i]...)
	}
	sortPieces(set.Labels)
	if set.Reads, err = dropReplaced(set.Reads); err != nil {
		return Set{}, err
	}
	posts, links := piecePosts(registered)
	set.Posts = mergePosts(append(set.Posts, posts...), set.Reads, links...)
	posts, linked, err := attach(set.Posts, collected)
	if err != nil {
		return Set{}, err
	}
	set.Posts, set.Reads = posts, append(set.Reads, linked...)
	if set.Runs, err = runs.Load(dataDir); err != nil {
		return Set{}, err
	}
	return set, nil
}

func list(dataDir string) ([]rawFile, error) {
	root := filepath.Join(dataDir, "raw")
	var files []rawFile
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() && path != root {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dataDir, path)
		if err != nil {
			return err
		}
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) != 4 {
			return fmt.Errorf("%s: want raw/<source>/<YYYY-MM-DD>/<file>", rel)
		}
		if _, err := time.Parse(time.DateOnly, parts[2]); err != nil {
			return fmt.Errorf("%s: folder %q is not a YYYY-MM-DD date", rel, parts[2])
		}
		files = append(files, rawFile{rel: filepath.ToSlash(rel), source: parts[1], date: parts[2]})
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	sort.SliceStable(files, func(i, j int) bool {
		if files[i].date != files[j].date {
			return files[i].date < files[j].date
		}
		return files[i].rel < files[j].rel
	})
	return files, err
}

func dropReplaced(reads []Read) ([]Read, error) {
	byPath := map[string]Read{}
	for _, r := range reads {
		byPath[r.Path] = r
	}
	replaced := map[string]bool{}
	for _, r := range reads {
		if r.Replaces == "" {
			continue
		}
		old, ok := byPath[r.Replaces]
		if !ok {
			return nil, fmt.Errorf("%s replaces %s, which is not a Raw read", r.Path, r.Replaces)
		}
		if old.Post != r.Post {
			return nil, fmt.Errorf("%s replaces %s, a read of another Post", r.Path, r.Replaces)
		}
		replaced[r.Replaces] = true
	}
	kept := reads[:0:0]
	for _, r := range reads {
		if !replaced[r.Path] {
			kept = append(kept, r)
		}
	}
	return kept, nil
}

type entered struct {
	at        time.Time
	post      content.PostID
	url       string
	published *time.Time
}

func mergePosts(posts []content.Post, reads []Read, links ...entered) []content.Post {
	byID := map[content.PostID]*content.Post{}
	var order []content.PostID
	for _, p := range posts {
		cur, ok := byID[p.ID]
		if !ok {
			byID[p.ID] = &p
			order = append(order, p.ID)
			continue
		}
		if p.URL != "" {
			cur.URL = p.URL
		}
		if p.Planned != nil {
			cur.Planned = p.Planned
		}
		if p.Published != nil {
			cur.Published = p.Published
		}
	}
	var updates []entered
	for _, r := range reads {
		if r.EnteredAt != nil {
			updates = append(updates, entered{at: *r.EnteredAt, post: r.Post, url: r.URL, published: r.PublishedAt})
		}
	}
	updates = append(updates, links...)
	sort.SliceStable(updates, func(i, j int) bool { return updates[i].at.Before(updates[j].at) })
	for _, u := range updates {
		p, ok := byID[u.post]
		if !ok {
			continue
		}
		if u.published != nil {
			p.Published = u.published
		}
		if u.url != "" {
			p.URL = u.url
		}
	}
	sort.Slice(order, func(i, j int) bool { return order[i] < order[j] })
	out := make([]content.Post, len(order))
	for i, id := range order {
		out[i] = *byID[id]
	}
	return out
}

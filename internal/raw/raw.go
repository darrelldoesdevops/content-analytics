// Package raw reads and writes the response archive under
// data/raw/<source>/<YYYY-MM-DD>/, the responses Raw reads come from:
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

// Number is one of the read's numbers, typed when ca read wrote the read
// under raw/manual/.
func (r Read) Number(m content.Metric, v float64) content.Number {
	return content.Number{Post: r.Post, Metric: m, Value: v, Kind: r.Kind, Source: r.Source, ReadAt: r.ReadAt, AsOf: r.AsOf, RawPath: r.Path, Typed: strings.HasPrefix(r.Path, "raw/manual/")}
}

// Set is the record put together. Strays are the listed Posts that matched
// no known link on their Platform, each the only Post of its own Piece;
// Links are every Link given, in record order; TakenOver maps each history
// Batch's Post another Post took over to that Post; Moves are the pairs
// {from, to} of Posts reads moved between, by a Link or a takeover.
type Set struct {
	Posts     []content.Post
	Reads     []Read
	Labels    []PieceLabels
	Totals    []AccountTotal
	Visits    []Visits
	Reach     []Reach
	Runs      []runs.Record
	Strays    []Stray
	Links     []Link
	Curves    []RetentionPoint
	TakenOver map[content.PostID]content.PostID
	Moves     map[[2]content.PostID]bool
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

// SheetPost is one row of a batch sheet as a Post, with the sheet it came
// from and its row.
type SheetPost struct {
	content.Post
	Path string
	Row  int
}

// Parts are the facts the archived responses hold, before they are put together:
// what the store keeps as its record tables, and what LoadParts reads from
// the archive under data/raw/. Reads with no Post are a collector's, found by
// their URL. Registrations are in the order they were made; Links are those
// entered with ca link.
type Parts struct {
	Sheets        []SheetPost
	Reads         []Read
	Registrations [][]PieceLabels
	Listed        []Listed
	Totals        []AccountTotal
	Visits        []Visits
	Reach         []Reach
	Links         []Link
	Curves        []RetentionPoint
}

func Load(dataDir string) (Set, error) {
	p, err := LoadParts(dataDir)
	if err != nil {
		return Set{}, err
	}
	return Assemble(p)
}

func LoadParts(dataDir string) (Parts, error) {
	files, err := list(dataDir)
	if err != nil {
		return Parts{}, err
	}
	var p Parts
	for _, f := range files {
		if err := p.addFile(dataDir, f); err != nil {
			return Parts{}, err
		}
	}
	return p, nil
}

// ArchivedParts is what the given archived files hold, each named relative to
// dataDir as raw/<source>/<YYYY-MM-DD>/<file>.
func ArchivedParts(dataDir string, rels ...string) (Parts, error) {
	var p Parts
	for _, rel := range rels {
		parts := strings.Split(filepath.ToSlash(rel), "/")
		if len(parts) != 4 || parts[0] != "raw" {
			return Parts{}, fmt.Errorf("%s: want raw/<source>/<YYYY-MM-DD>/<file>", rel)
		}
		if err := p.addFile(dataDir, rawFile{rel: filepath.ToSlash(rel), source: parts[1], date: parts[2]}); err != nil {
			return Parts{}, err
		}
	}
	return p, nil
}

func (p *Parts) addFile(dataDir string, f rawFile) error {
	b, err := os.ReadFile(filepath.Join(dataDir, f.rel))
	if err != nil {
		return err
	}
	switch {
	case f.source == "sheet" && strings.HasSuffix(f.rel, ".csv"):
		batch, _, _ := strings.Cut(strings.TrimSuffix(filepath.Base(f.rel), ".csv"), "-")
		s, err := ParseSheet(b, batch, f.rel)
		if err != nil {
			return err
		}
		for i, post := range s.Posts {
			p.Sheets = append(p.Sheets, SheetPost{Post: post, Path: f.rel, Row: i + 1})
		}
		p.Reads = append(p.Reads, s.Reads...)
	case f.source == "manual" && strings.HasSuffix(f.rel, ".json"):
		r, err := ParseManual(b, f.rel)
		if err != nil {
			return err
		}
		p.Reads = append(p.Reads, r)
	case f.source == "labels" && strings.HasSuffix(f.rel, labelsSuffix):
	case f.source == "labels" && strings.HasSuffix(f.rel, piecesSuffix):
		pieces, err := loadPieces(dataDir, f, b)
		if err != nil {
			return err
		}
		p.Registrations = append(p.Registrations, pieces)
	case f.source == "link" && strings.HasSuffix(f.rel, ".json"):
		l, err := ParseLink(b, f.rel)
		if err != nil {
			return err
		}
		p.Links = append(p.Links, l)
	case f.source == "sheet" || f.source == "manual" || f.source == "labels" || f.source == "link":
		return fmt.Errorf("%s: no reader for this archived response", f.rel)
	default:
		c, err := Parse(f.source, b, f.rel)
		if err != nil {
			return err
		}
		p.Add(c, f.rel)
	}
	return nil
}

// Add adds what a collector's archived response at path holds.
func (p *Parts) Add(c Collected, path string) {
	for _, l := range c.Listed {
		l.Path = path
		p.Listed = append(p.Listed, l)
	}
	p.Reads = append(p.Reads, c.Reads...)
	p.Totals = append(p.Totals, c.Totals...)
	for _, v := range c.Visits {
		v.Path = path
		p.Visits = append(p.Visits, v)
	}
	for _, r := range c.Reach {
		r.Path = path
		p.Reach = append(p.Reach, r)
	}
	p.Curves = append(p.Curves, c.Curves...)
}

// Assemble puts the facts together: Posts from sheets, registrations,
// listings and the links and publish times typed with reads; each read on
// its Post, a replaced read left out; and each Batch's latest Labels.
func Assemble(p Parts) (Set, error) {
	var set Set
	for _, s := range p.Sheets {
		set.Posts = append(set.Posts, s.Post)
	}
	var collected Collected
	for _, r := range p.Reads {
		if r.Post == "" {
			collected.Reads = append(collected.Reads, r)
		} else {
			set.Reads = append(set.Reads, r)
		}
	}
	collected.Listed = p.Listed
	set.Totals, set.Visits, set.Reach = p.Totals, p.Visits, p.Reach
	latest := map[string]int{}
	for i, pieces := range p.Registrations {
		if len(pieces) > 0 {
			latest[pieces[0].Batch] = i
		}
	}
	for _, i := range latest {
		set.Labels = append(set.Labels, p.Registrations[i]...)
	}
	sortPieces(set.Labels)
	var crossed []crossing
	var err error
	if set.Reads, crossed, err = splitReplaced(set.Reads); err != nil {
		return Set{}, err
	}
	posts, links := piecePosts(p.Registrations)
	posts = append(set.Posts, posts...)
	byHand, entered := linkedPosts(posts, p.Links)
	set.Posts = mergePosts(append(posts, byHand...), set.Reads, append(links, entered...)...)
	settleLinks(set.Posts, p.Links)
	set.Posts, set.TakenOver = takeOver(set.Posts, set.Reads, historyBatches(p.Sheets, p.Registrations))
	set.Moves = Moves(p.Listed, p.Links)
	for from, to := range set.TakenOver {
		set.Moves[[2]content.PostID{from, to}] = true
	}
	if err := checkCrossed(crossed, set.Moves); err != nil {
		return Set{}, err
	}
	set.Links = p.Links
	posts, linked, strays, err := attach(set.Posts, collected)
	if err != nil {
		return Set{}, err
	}
	set.Posts, set.Reads, set.Strays = posts, append(set.Reads, linked...), strays
	if set.Curves, err = attachRetention(set.Posts, p.Curves); err != nil {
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

type crossing struct {
	path, replaces string
	from, to       content.PostID
}

func dropReplaced(reads []Read, moved map[[2]content.PostID]bool) ([]Read, error) {
	kept, crossed, err := splitReplaced(reads)
	if err == nil {
		err = checkCrossed(crossed, moved)
	}
	return kept, err
}

func checkCrossed(crossed []crossing, moved map[[2]content.PostID]bool) error {
	for _, c := range crossed {
		if !moved[[2]content.PostID{c.from, c.to}] {
			return fmt.Errorf("%s replaces %s, a read of another Post that no link moved here", c.path, c.replaces)
		}
	}
	return nil
}

func splitReplaced(reads []Read) ([]Read, []crossing, error) {
	byPath := map[string]Read{}
	for _, r := range reads {
		byPath[r.Path] = r
	}
	replaced := map[string]bool{}
	var crossed []crossing
	for _, r := range reads {
		if r.Replaces == "" {
			continue
		}
		old, ok := byPath[r.Replaces]
		if !ok {
			return nil, nil, fmt.Errorf("%s replaces %s, which is not a Raw read", r.Path, r.Replaces)
		}
		if old.Post != r.Post {
			crossed = append(crossed, crossing{r.Path, r.Replaces, old.Post, r.Post})
		}
		replaced[r.Replaces] = true
	}
	kept := reads[:0:0]
	for _, r := range reads {
		if !replaced[r.Path] {
			kept = append(kept, r)
		}
	}
	return kept, crossed, nil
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

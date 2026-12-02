package raw

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"go.yaml.in/yaml/v3"
)

const (
	piecesSuffix  = "-pieces.json"
	labelsSuffix  = "-labels.yaml"
	registeredUTC = "20060102T150405Z"
)

// Vocabulary is labels.yaml read in: for each Dimension, every value and
// alias, lowercased, mapped to the value it stands for.
type Vocabulary map[content.Dimension]map[string]string

func normal(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

func ParseVocabulary(b []byte, path string) (Vocabulary, error) {
	var file map[string]map[string][]string
	if err := yaml.Unmarshal(b, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	for name := range file {
		if !slices.Contains(content.Dimensions, content.Dimension(name)) {
			return nil, fmt.Errorf("%s: unknown dimension %q", path, name)
		}
	}
	v := Vocabulary{}
	for _, d := range content.Dimensions {
		values, given := file[string(d)]
		if !given && slices.Contains(content.AddedLater, d) {
			continue
		}
		if len(values) == 0 {
			return nil, fmt.Errorf("%s: %s has no values", path, d)
		}
		names := map[string]string{}
		sorted := slices.Sorted(maps.Keys(values))
		for _, value := range sorted {
			if value == "" || value != normal(value) {
				return nil, fmt.Errorf("%s: %s value %q must be lowercase with no spaces around it", path, d, value)
			}
			names[value] = value
		}
		for _, value := range sorted {
			for _, alias := range values[value] {
				if other, dup := names[normal(alias)]; dup && other != value {
					return nil, fmt.Errorf("%s: %s alias %q of %s already stands for %s", path, d, alias, value, other)
				}
				names[normal(alias)] = value
			}
		}
		v[d] = names
	}
	return v, nil
}

func (v Vocabulary) Value(d content.Dimension, s string) (string, error) {
	if value, ok := v[d][normal(s)]; ok {
		return value, nil
	}
	return "", fmt.Errorf("%s %q is not a value or alias in labels.yaml", d, s)
}

// PieceLabels is one Piece's entry in a registered pieces.json, with each
// alias turned into its value. A Label left out is missing from Labels.
type PieceLabels struct {
	Piece        content.PieceID
	Batch        string
	Name         string
	Labels       map[content.Dimension]string
	Tactic       string
	Links        map[content.Platform]string
	Path         string
	RegisteredAt time.Time
}

type piecesFile struct {
	Batch  string       `json:"batch"`
	Pieces []pieceEntry `json:"pieces"`
}

type pieceEntry struct {
	Name         string            `json:"name"`
	Job          string            `json:"job"`
	Topic        string            `json:"topic"`
	Format       string            `json:"format"`
	Look         string            `json:"look"`
	Opening      string            `json:"opening"`
	CallToAction string            `json:"call_to_action"`
	CTADelivery  string            `json:"cta_delivery"`
	Tactic       string            `json:"tactic"`
	Posts        map[string]string `json:"posts"`
}

func (e pieceEntry) label(d content.Dimension) string {
	return map[content.Dimension]string{
		content.Job: e.Job, content.Topic: e.Topic, content.Format: e.Format,
		content.Look: e.Look, content.Opening: e.Opening, content.CallToAction: e.CallToAction,
		content.CTADelivery: e.CTADelivery,
	}[d]
}

func ParsePieces(b []byte, vocab Vocabulary, path string, registered time.Time) (string, []PieceLabels, error) {
	var f piecesFile
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return "", nil, fmt.Errorf("%s: %w", path, err)
	}
	if err := checkName("batch", f.Batch); err != nil {
		return "", nil, fmt.Errorf("%s: %w", path, err)
	}
	if len(f.Pieces) == 0 {
		return "", nil, fmt.Errorf("%s: no pieces", path)
	}
	seen := map[string]bool{}
	out := make([]PieceLabels, 0, len(f.Pieces))
	for _, e := range f.Pieces {
		if err := checkName("piece", e.Name); err != nil {
			return "", nil, fmt.Errorf("%s: %w", path, err)
		}
		if seen[e.Name] {
			return "", nil, fmt.Errorf("%s: Piece %s is listed twice", path, e.Name)
		}
		seen[e.Name] = true
		p := PieceLabels{
			Piece: content.NewPieceID(f.Batch, e.Name), Batch: f.Batch, Name: e.Name,
			Labels: map[content.Dimension]string{}, Tactic: strings.TrimSpace(e.Tactic),
			Links: map[content.Platform]string{}, Path: path, RegisteredAt: registered,
		}
		for _, d := range content.Dimensions {
			given := strings.TrimSpace(e.label(d))
			if given == "" {
				continue
			}
			value, err := vocab.Value(d, given)
			if err != nil {
				return "", nil, fmt.Errorf("%s: Piece %s: %w", path, e.Name, err)
			}
			p.Labels[d] = value
		}
		for name, link := range e.Posts {
			platform, err := content.ParsePlatform(name)
			if err != nil {
				return "", nil, fmt.Errorf("%s: Piece %s: %w", path, e.Name, err)
			}
			if link = strings.TrimSpace(link); link == "" {
				continue
			}
			if err := CheckURL(link); err != nil {
				return "", nil, fmt.Errorf("%s: Piece %s %s: %w", path, e.Name, platform, err)
			}
			p.Links[platform] = link
		}
		out = append(out, p)
	}
	return f.Batch, out, nil
}

type Registration struct {
	Batch      string
	Pieces     int
	PiecesPath string
	LabelsPath string
	Copied     bool
}

// Register checks a Batch's pieces.json against labels.yaml and copies both
// into raw/labels/<YYYY-MM-DD>/ as <batch>-<YYYYMMDDTHHMMSSZ>-pieces.json and
// -labels.yaml, the folder dated in Pacific time and the name stamped in UTC. Nothing is written when a check fails, or when both files are
// the same as the latest copies.
func Register(dataDir, piecesSrc, labelsSrc string, now time.Time) (Registration, error) {
	pb, err := os.ReadFile(piecesSrc)
	if err != nil {
		return Registration{}, err
	}
	lb, err := os.ReadFile(labelsSrc)
	if err != nil {
		return Registration{}, err
	}
	vocab, err := ParseVocabulary(lb, labelsSrc)
	if err != nil {
		return Registration{}, err
	}
	batch, pieces, err := ParsePieces(pb, vocab, piecesSrc, now)
	if err != nil {
		return Registration{}, err
	}
	r := Registration{Batch: batch, Pieces: len(pieces)}
	copies, err := filepath.Glob(filepath.Join(dataDir, "raw", "labels", "*", batch+"-*"+piecesSuffix))
	if err != nil {
		return Registration{}, err
	}
	if len(copies) > 0 {
		latest := copies[len(copies)-1]
		labels := strings.TrimSuffix(latest, piecesSuffix) + labelsSuffix
		if same(latest, pb) && same(labels, lb) {
			r.PiecesPath, r.LabelsPath = relTo(dataDir, latest), relTo(dataDir, labels)
			return r, nil
		}
	}
	local := now.In(content.Pacific)
	base := filepath.ToSlash(filepath.Join("raw", "labels", local.Format(time.DateOnly), batch+"-"+now.UTC().Format(registeredUTC)))
	r.PiecesPath, r.LabelsPath, r.Copied = base+piecesSuffix, base+labelsSuffix, true
	if err := writeNew(filepath.Join(dataDir, r.LabelsPath), lb); err != nil {
		return Registration{}, err
	}
	if err := writeNew(filepath.Join(dataDir, r.PiecesPath), pb); err != nil {
		_ = os.Remove(filepath.Join(dataDir, r.LabelsPath))
		return Registration{}, err
	}
	return r, nil
}

func same(path string, b []byte) bool {
	old, err := os.ReadFile(path)
	return err == nil && bytes.Equal(old, b)
}

func relTo(dataDir, path string) string {
	rel, err := filepath.Rel(dataDir, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

func loadPieces(dataDir string, f rawFile, b []byte) ([]PieceLabels, error) {
	labelsRel := strings.TrimSuffix(f.rel, piecesSuffix) + labelsSuffix
	lb, err := os.ReadFile(filepath.Join(dataDir, labelsRel))
	if err != nil {
		return nil, fmt.Errorf("%s: no %s beside it: %w", f.rel, filepath.Base(labelsRel), err)
	}
	vocab, err := ParseVocabulary(lb, labelsRel)
	if err != nil {
		return nil, err
	}
	_, clock, _ := strings.Cut(strings.TrimSuffix(filepath.Base(f.rel), piecesSuffix), "-")
	registered, err := time.Parse(registeredUTC, clock)
	if err != nil {
		return nil, fmt.Errorf("%s: want <batch>-<YYYYMMDDTHHMMSSZ>%s: %w", f.rel, piecesSuffix, err)
	}
	_, pieces, err := ParsePieces(b, vocab, f.rel, registered)
	return pieces, err
}

func piecePosts(registrations [][]PieceLabels) ([]content.Post, []entered) {
	var posts []content.Post
	var links []entered
	last := map[content.PostID]string{}
	for _, pieces := range registrations {
		for _, p := range pieces {
			for _, pl := range content.Platforms {
				link, ok := p.Links[pl]
				if !ok {
					continue
				}
				id := p.Piece.Post(pl)
				posts = append(posts, content.Post{ID: id, Piece: p.Piece, Batch: p.Batch, PieceName: p.Name, Platform: pl})
				if last[id] != link {
					last[id] = link
					links = append(links, entered{at: p.RegisteredAt, post: id, url: link})
				}
			}
		}
	}
	return posts, links
}

func sortPieces(pieces []PieceLabels) {
	sort.Slice(pieces, func(i, j int) bool { return pieces[i].Piece < pieces[j].Piece })
}

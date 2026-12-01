package raw

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

// Entry is a Raw read Darrell typed in. Through is set only for a daily
// bucket: the last Pacific day the platform's total covers. Replaces names an
// earlier manual Raw read (path relative to data/) that this one corrects.
type Entry struct {
	Piece       content.PieceID
	Platform    content.Platform
	ReadAt      time.Time
	Through     *time.Time
	Source      content.Source
	PublishedAt *time.Time
	Replaces    string
	Numbers     content.Numbers
}

// manualFile is the JSON layout of a manual Raw read. Numbers holds pointers
// so that a JSON null is caught instead of decoding as zero.
type manualFile struct {
	Piece       string              `json:"piece"`
	Platform    string              `json:"platform"`
	ReadAt      string              `json:"read_at"`
	Kind        string              `json:"kind"`
	Through     string              `json:"through,omitempty"`
	Source      string              `json:"source"`
	PublishedAt string              `json:"published_at,omitempty"`
	EnteredAt   string              `json:"entered_at"`
	Replaces    string              `json:"replaces,omitempty"`
	Numbers     map[string]*float64 `json:"numbers"`
}

// WriteManual saves an Entry as a new Raw read in
// dataDir/raw/manual/<read date>/<entered>-<post>.json and returns its path
// relative to dataDir.
func WriteManual(dataDir string, e Entry, entered time.Time) (string, error) {
	if e.Numbers.Len() == 0 {
		return "", fmt.Errorf("no numbers given")
	}
	f := manualFile{
		Piece:     string(e.Piece),
		Platform:  string(e.Platform),
		ReadAt:    e.ReadAt.In(content.Pacific).Format(time.RFC3339),
		Kind:      string(content.Poll),
		Source:    string(e.Source),
		EnteredAt: entered.In(content.Pacific).Format(enteredLayout),
		Replaces:  e.Replaces,
		Numbers:   map[string]*float64{},
	}
	if e.Through != nil {
		f.Kind = string(content.Daily)
		f.Through = e.Through.In(content.Pacific).Format(time.DateOnly)
	}
	if e.PublishedAt != nil {
		f.PublishedAt = e.PublishedAt.In(content.Pacific).Format(time.RFC3339)
	}
	for m, v := range e.Numbers.All() {
		f.Numbers[string(m)] = &v
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return "", err
	}
	b = append(b, '\n')
	post := e.Piece.Post(e.Platform)
	rel := filepath.ToSlash(filepath.Join("raw", "manual",
		e.ReadAt.In(content.Pacific).Format(time.DateOnly),
		entered.UTC().Format("20060102T150405.000Z")+"-"+string(post)+".json"))
	if _, err := ParseManual(b, rel); err != nil {
		return "", err
	}
	return rel, writeNew(filepath.Join(dataDir, rel), b)
}

const enteredLayout = "2006-01-02T15:04:05.000Z07:00"

func ParseManual(b []byte, path string) (Read, error) {
	var f manualFile
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return Read{}, fmt.Errorf("%s: %w", path, err)
	}
	fail := func(format string, args ...any) (Read, error) {
		return Read{}, fmt.Errorf("%s: "+format, append([]any{path}, args...)...)
	}
	if f.Piece == "" {
		return fail("no piece")
	}
	platform, err := content.ParsePlatform(f.Platform)
	if err != nil {
		return fail("%v", err)
	}
	source, err := content.ParseSource(f.Source)
	if err != nil {
		return fail("%v", err)
	}
	readAt, err := time.Parse(time.RFC3339, f.ReadAt)
	if err != nil {
		return fail("read_at: %v", err)
	}
	entered, err := time.Parse(time.RFC3339, f.EnteredAt)
	if err != nil {
		return fail("entered_at: %v", err)
	}
	r := Read{Path: path, Post: content.PieceID(f.Piece).Post(platform), ReadAt: readAt, AsOf: readAt, Source: source, EnteredAt: &entered, Replaces: f.Replaces}
	if r.Replaces == path {
		return fail("a Raw read cannot replace itself")
	}
	switch content.Kind(f.Kind) {
	case content.Poll:
		r.Kind = content.Poll
		if f.Through != "" {
			return fail("a poll has no through date")
		}
	case content.Daily:
		r.Kind = content.Daily
		day, err := time.ParseInLocation(time.DateOnly, f.Through, content.Pacific)
		if err != nil {
			return fail("a daily bucket needs through=YYYY-MM-DD: %v", err)
		}
		r.AsOf = content.EndOfDay(day)
		if r.AsOf.After(readAt) {
			return fail("through %s ends after read_at", f.Through)
		}
	default:
		return fail("kind %q (want poll or daily)", f.Kind)
	}
	if f.PublishedAt != "" {
		t, err := time.Parse(time.RFC3339, f.PublishedAt)
		if err != nil {
			return fail("published_at: %v", err)
		}
		r.PublishedAt = &t
	}
	if len(f.Numbers) == 0 {
		return fail("no numbers")
	}
	for name, v := range f.Numbers {
		m, err := content.ParseMetric(name)
		if err != nil {
			return fail("%v", err)
		}
		if v == nil {
			return fail("%s is null; leave a number out when it was not read", name)
		}
		if *v < 0 {
			return fail("%s is negative", name)
		}
		r.Numbers.Set(m, *v)
	}
	return r, nil
}

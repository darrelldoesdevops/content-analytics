package raw

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

type Entry struct {
	Piece        content.PieceID
	Platform     content.Platform
	ReadAt       time.Time
	DailyThrough *time.Time
	Source       content.Source
	PublishedAt  *time.Time
	URL          string
	Replaces     string
	Numbers      content.Numbers
}

type manualFile struct {
	Piece       string              `json:"piece"`
	Platform    string              `json:"platform"`
	ReadAt      string              `json:"read_at"`
	Kind        string              `json:"kind"`
	Through     string              `json:"through,omitempty"`
	Source      string              `json:"source"`
	PublishedAt string              `json:"published_at,omitempty"`
	URL         string              `json:"url,omitempty"`
	EnteredAt   string              `json:"entered_at"`
	Replaces    string              `json:"replaces,omitempty"`
	Numbers     map[string]*float64 `json:"numbers"`
}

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
		URL:       e.URL,
		Replaces:  e.Replaces,
		Numbers:   map[string]*float64{},
	}
	if e.DailyThrough != nil {
		f.Kind = string(content.Daily)
		f.Through = e.DailyThrough.In(content.Pacific).Format(time.DateOnly)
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
	return writeUnique(dataDir, filepath.ToSlash(filepath.Join("raw", "manual",
		e.ReadAt.In(content.Pacific).Format(time.DateOnly),
		entered.UTC().Format("20060102T150405.000Z")+"-"+string(post)+".json")), b,
		func(rel string) error {
			if rel == e.Replaces {
				return errNameTaken
			}
			_, err := ParseManual(b, rel)
			return err
		})
}

var errNameTaken = errors.New("name taken")

func writeUnique(dataDir, rel string, b []byte, check func(rel string) error) (string, error) {
	ext := filepath.Ext(rel)
	base := strings.TrimSuffix(rel, ext)
	for n := 1; ; n++ {
		name := rel
		if n > 1 {
			name = fmt.Sprintf("%s-%d%s", base, n, ext)
		}
		if err := check(name); errors.Is(err, errNameTaken) {
			continue
		} else if err != nil {
			return "", err
		}
		path := filepath.Join(dataDir, filepath.FromSlash(name))
		err := writeNew(path, b)
		if errors.Is(err, os.ErrExist) && n < 1000 && !same(path, b) {
			continue
		}
		return name, err
	}
}

func CheckURL(s string) error {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return fmt.Errorf("url %q: want a full http or https link", s)
	}
	return nil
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
	r := Read{Path: path, Post: content.PieceID(f.Piece).Post(platform), ReadAt: readAt, AsOf: readAt, Source: source, EnteredAt: &entered, URL: f.URL, Replaces: f.Replaces}
	if f.URL != "" {
		if err := CheckURL(f.URL); err != nil {
			return fail("%v", err)
		}
	}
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

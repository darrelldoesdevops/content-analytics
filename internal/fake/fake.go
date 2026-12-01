// Package fake is a made-up collector over a fixture folder such as
// testdata/pass/fake/. It stands in for the YouTube, TikTok, Instagram and
// checkout collectors so the Daily pass can be driven end to end with no
// login and no real number. Its responses are archived under raw/fake/.
//
// The folder holds platform.json: the Posts the made-up Platform lists, the
// numbers it returns for each link, its account totals, and an optional
// "skip" reason that makes every pass skip it.
package fake

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

const Source = "fake"

func init() { raw.RegisterParser(Source, Parse) }

type post struct {
	Platform    string `json:"platform"`
	ID          string `json:"id"`
	URL         string `json:"url"`
	PublishedAt string `json:"published_at"`
}

type total struct {
	Platform string  `json:"platform"`
	Metric   string  `json:"metric"`
	Value    float64 `json:"value"`
	From     string  `json:"from"`
	Through  string  `json:"through"`
}

type fixture struct {
	Skip          string                         `json:"skip"`
	Posts         []post                         `json:"posts"`
	Numbers       map[string]map[string]*float64 `json:"numbers"`
	AccountTotals []total                        `json:"account_totals"`
}

type read struct {
	URL     string              `json:"url"`
	Numbers map[string]*float64 `json:"numbers"`
}

type response struct {
	At            string  `json:"at"`
	Posts         []post  `json:"posts,omitempty"`
	Reads         []read  `json:"reads,omitempty"`
	AccountTotals []total `json:"account_totals,omitempty"`
}

type Collector struct{ f fixture }

func New(dir string) (*Collector, error) {
	b, err := os.ReadFile(filepath.Join(dir, "platform.json"))
	if err != nil {
		return nil, err
	}
	var f fixture
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	return &Collector{f: f}, nil
}

func (c *Collector) Source() string { return Source }

func (c *Collector) Platforms() []content.Platform { return content.Platforms }

func (c *Collector) List(now time.Time) (pass.Response, error) {
	if c.f.Skip != "" {
		return pass.Response{}, pass.Skip(c.f.Skip)
	}
	r := response{At: now.Format(time.RFC3339)}
	for _, p := range c.f.Posts {
		t, err := time.Parse(time.RFC3339, p.PublishedAt)
		if err != nil {
			return pass.Response{}, err
		}
		if !t.After(now) {
			r.Posts = append(r.Posts, p)
		}
	}
	today := now.In(content.Pacific).Format(time.DateOnly)
	for _, a := range c.f.AccountTotals {
		if a.Through < today {
			r.AccountTotals = append(r.AccountTotals, a)
		}
	}
	return encode("list.json", r)
}

func (c *Collector) Read(now time.Time, due []pass.Due) (pass.Response, error) {
	if c.f.Skip != "" {
		return pass.Response{}, pass.Skip(c.f.Skip)
	}
	byLink := map[string]string{}
	for link := range c.f.Numbers {
		byLink[raw.LinkKey(link)] = link
	}
	r := response{At: now.Format(time.RFC3339)}
	seen := map[string]bool{}
	for _, d := range due {
		link, ok := byLink[raw.LinkKey(d.Post.URL)]
		if d.Post.URL == "" || !ok || seen[link] {
			continue
		}
		seen[link] = true
		r.Reads = append(r.Reads, read{URL: d.Post.URL, Numbers: c.f.Numbers[link]})
	}
	if len(r.Reads) == 0 {
		return pass.Response{}, nil
	}
	return encode("read.json", r)
}

func encode(name string, r response) (pass.Response, error) {
	b, err := json.MarshalIndent(r, "", "  ")
	return pass.Response{Name: name, Body: append(b, '\n')}, err
}

func Parse(b []byte, path string) (raw.Collected, error) {
	var r response
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return raw.Collected{}, err
	}
	at, err := time.Parse(time.RFC3339, r.At)
	if err != nil {
		return raw.Collected{}, fmt.Errorf("at: %w", err)
	}
	var c raw.Collected
	for _, p := range r.Posts {
		l := raw.Listed{Platform: content.Platform(p.Platform), Key: p.ID, URL: p.URL}
		if p.PublishedAt != "" {
			t, err := time.Parse(time.RFC3339, p.PublishedAt)
			if err != nil {
				return raw.Collected{}, fmt.Errorf("%s published_at: %w", p.URL, err)
			}
			l.PublishedAt = &t
		}
		c.Listed = append(c.Listed, l)
	}
	for _, rd := range r.Reads {
		var n content.Numbers
		for name, v := range rd.Numbers {
			m, err := content.ParseMetric(name)
			if err != nil {
				return raw.Collected{}, err
			}
			if v == nil || *v < 0 {
				return raw.Collected{}, fmt.Errorf("%s %s is missing or negative; leave out a number that was not read", rd.URL, name)
			}
			n.Set(m, *v)
		}
		c.Reads = append(c.Reads, raw.Read{Path: path, URL: rd.URL, ReadAt: at, AsOf: at, Kind: content.Poll, Source: content.API, Numbers: n})
	}
	for _, a := range r.AccountTotals {
		platform, err := content.ParsePlatform(a.Platform)
		if err != nil {
			return raw.Collected{}, err
		}
		from, err1 := time.ParseInLocation(time.DateOnly, a.From, content.Pacific)
		through, err2 := time.ParseInLocation(time.DateOnly, a.Through, content.Pacific)
		if err := errors.Join(err1, err2); err != nil {
			return raw.Collected{}, fmt.Errorf("account total %s: %w", a.Metric, err)
		}
		c.Totals = append(c.Totals, raw.AccountTotal{Platform: platform, Metric: a.Metric, Value: a.Value, From: from, Through: through, ReadAt: at, Source: content.API, Path: path})
	}
	return c, nil
}

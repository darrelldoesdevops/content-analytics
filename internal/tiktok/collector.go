package tiktok

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

// Collector lists the account's Posts from Studio's content page and reads
// each due Post's insight JSON from its Studio analytics page. base is Home,
// or a local fake's address.
type Collector struct{ studio }

func New(b Browser, base string) *Collector { return &Collector{studio{b: b, base: base}} }

// Close closes the browser, when it is one that closes.
func (c *Collector) Close() error {
	if b, ok := c.b.(io.Closer); ok {
		return b.Close()
	}
	return nil
}

func (c *Collector) Source() string { return Source }

func (c *Collector) Platforms() []content.Platform { return []content.Platform{content.TikTok} }

func (c *Collector) List(now time.Time) (pass.Response, error) {
	if err := c.session(now); err != nil {
		return pass.Response{}, err
	}
	body, err := c.json(ListPage, ListAPI)
	if err != nil {
		return pass.Response{}, err
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "{\n  \"at\": %s,\n  \"list\": ", quote(now.Format(time.RFC3339)))
	b.Write(bytes.TrimSpace(body))
	b.WriteString("\n}\n")
	return pass.Response{Name: "list.json", Body: b.Bytes()}, nil
}

func (c *Collector) Read(now time.Time, due []pass.Due) (pass.Response, error) {
	if err := c.session(now); err != nil {
		return pass.Response{}, err
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "{\n  \"at\": %s,\n  \"reads\": [", quote(now.Format(time.RFC3339)))
	var tried, read, failed []string
	for _, d := range due {
		id := PostID(d.Post.URL)
		if id == "" || slices.Contains(tried, id) {
			continue
		}
		tried = append(tried, id)
		body, err := c.json(PostPage+id, InsightAPI)
		if err == nil {
			_, err = parseInsight(body, d.Post.URL, d.Post.Published, now, "")
		}
		var skip *pass.SkipError
		switch {
		case errors.As(err, &skip):
			return pass.Response{}, err
		case errors.Is(err, errNotFound):
			continue
		case err != nil:
			failed = append(failed, fmt.Sprintf("%s: %v", id, err))
			continue
		}
		if len(read) > 0 {
			b.WriteString(",")
		}
		read = append(read, id)
		fmt.Fprintf(&b, "\n    {\"url\": %s", quote(d.Post.URL))
		if d.Post.Published != nil {
			fmt.Fprintf(&b, ", \"published_at\": %s", quote(d.Post.Published.Format(time.RFC3339)))
		}
		b.WriteString(", \"insight\": ")
		b.Write(bytes.TrimSpace(body))
		b.WriteString("}")
	}
	if len(read) == 0 {
		if len(failed) > 0 {
			return pass.Response{}, fmt.Errorf("no Post's insight could be read: %s", strings.Join(failed, "; "))
		}
		return pass.Response{}, nil
	}
	b.WriteString("\n  ]\n}\n")
	return pass.Response{Name: "insight.json", Body: b.Bytes()}, nil
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

type archived struct {
	At    string          `json:"at"`
	List  json.RawMessage `json:"list"`
	Reads []struct {
		URL         string          `json:"url"`
		PublishedAt string          `json:"published_at"`
		Insight     json.RawMessage `json:"insight"`
	} `json:"reads"`
}

type listing struct {
	User *struct {
		UniqueID string `json:"unique_id"`
	} `json:"user"`
	Items []struct {
		ID         string `json:"item_id"`
		CreateTime *int64 `json:"create_time"`
	} `json:"item_list"`
}

// Parse reads a response Collector archived under raw/tiktok/: the Posts a
// list.json names, or the numbers in each insight of an insight.json.
func Parse(b []byte, path string) (raw.Collected, error) {
	var a archived
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return raw.Collected{}, err
	}
	at, err := time.Parse(time.RFC3339, a.At)
	if err != nil {
		return raw.Collected{}, fmt.Errorf("at: %w", err)
	}
	var c raw.Collected
	if a.List != nil {
		if c.Listed, err = parseList(a.List); err != nil {
			return raw.Collected{}, err
		}
	}
	for _, r := range a.Reads {
		var published *time.Time
		if r.PublishedAt != "" {
			t, err := time.Parse(time.RFC3339, r.PublishedAt)
			if err != nil {
				return raw.Collected{}, fmt.Errorf("%s published_at: %w", r.URL, err)
			}
			published = &t
		}
		reads, err := parseInsight(r.Insight, r.URL, published, at, path)
		if err != nil {
			return raw.Collected{}, fmt.Errorf("%s: %w", r.URL, err)
		}
		c.Reads = append(c.Reads, reads...)
	}
	return c, nil
}

func parseList(b []byte) ([]raw.Listed, error) {
	var l listing
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	if l.User == nil || l.User.UniqueID == "" {
		return nil, errors.New("list: no user.unique_id to build Post links from")
	}
	var out []raw.Listed
	for _, it := range l.Items {
		if it.ID == "" {
			return nil, errors.New("list: an item with no item_id")
		}
		p := raw.Listed{Platform: content.TikTok, Key: it.ID, URL: postLink(l.User.UniqueID, it.ID)}
		if it.CreateTime != nil {
			t := time.Unix(*it.CreateTime, 0).UTC()
			p.PublishedAt = &t
		}
		out = append(out, p)
	}
	return out, nil
}

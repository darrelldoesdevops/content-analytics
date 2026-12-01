package tiktok

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

// Collector lists the account's Posts from Studio's content page, page by
// page, and reads each due Post's insight JSON from its Studio analytics
// page. base is Home, or a local fake's address. handle is the account's
// TikTok handle (TIKTOK_HANDLE), which every Post link holds: Studio's list
// does not name it.
type Collector struct {
	studio
	handle string
}

func New(b Browser, base, handle string) *Collector {
	return &Collector{studio: studio{b: b, base: base}, handle: strings.TrimPrefix(strings.TrimSpace(handle), "@")}
}

// MaxListPages caps how many pages of Studio's list one pass reads.
const MaxListPages = 20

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
	if !handlePattern.MatchString(c.handle) {
		return pass.Response{}, pass.Skip(fmt.Sprintf("set %s in .env to the TikTok handle, for example %s=yourname; every Post link holds it", HandleName, HandleName))
	}
	if err := c.session(now); err != nil {
		return pass.Response{}, err
	}
	p, err := c.b.Open(c.base+ListPage, ListAPI)
	if err != nil {
		return pass.Response{}, err
	}
	body, err := landed(p, ListPage)
	if err == nil {
		err = answered(ListPage, body)
	}
	if err != nil {
		return pass.Response{}, err
	}
	pages := [][]byte{body}
	var notes []string
	seen := len(listItems(body))
	from := p.From
	for len(pages) < MaxListPages {
		more, cursor := listMore(body)
		if !more {
			break
		}
		got := false
		for _, next := range nextPages(from, cursor, seen) {
			p, err := c.b.Fetch(next)
			if err == nil {
				body, err = landed(p, ListPage)
			}
			if err == nil {
				err = answered(ListPage, body)
			}
			var skip *pass.SkipError
			if errors.As(err, &skip) {
				return pass.Response{}, err
			}
			page := fmt.Sprintf("list page %d", len(pages)+1)
			if err != nil {
				notes = append(notes, fmt.Sprintf("%s: %v", page, err))
				continue
			}
			pages = append(pages, body)
			n := len(listItems(body))
			if n == 0 {
				notes = append(notes, fmt.Sprintf("%s: %s gave no items", page, query(next)))
				continue
			}
			seen += n
			from, got = next, true
			break
		}
		if !got {
			break
		}
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "{\n  \"at\": %s,\n  \"handle\": %s,\n  \"pages\": [", quote(now.Format(time.RFC3339)), quote(c.handle))
	for i, pg := range pages {
		if i > 0 {
			b.WriteString(",")
		}
		b.WriteString("\n    ")
		b.Write(bytes.TrimSpace(pg))
	}
	b.WriteString("\n  ]\n}\n")
	for _, pg := range pages {
		_, dropped := listPosts(pg, c.handle, now)
		notes = append(notes, dropped...)
	}
	return pass.Response{Name: "list.json", Body: b.Bytes(), Notes: notes}, nil
}

// HandleName is the .env name of the account's TikTok handle.
const HandleName = "TIKTOK_HANDLE"

var handlePattern = regexp.MustCompile(`^[A-Za-z0-9._]{1,64}$`)

func listItems(body []byte) []listItem {
	var l listing
	if json.Unmarshal(body, &l) != nil {
		return nil
	}
	return l.Items
}

func listMore(body []byte) (bool, int64) {
	var l listing
	if json.Unmarshal(body, &l) != nil || !l.HasMore {
		return false, 0
	}
	cursor, ok := l.Cursor.int64()
	return ok, cursor
}

func nextPages(from string, cursor int64, seen int) []string {
	u, err := url.Parse(from)
	if from == "" || err != nil {
		return nil
	}
	var out []string
	try := func(key string, v int64) {
		q := u.Query()
		if q.Get(key) == strconv.FormatInt(v, 10) {
			return
		}
		q.Set(key, strconv.FormatInt(v, 10))
		next := *u
		next.RawQuery = q.Encode()
		if s := next.String(); !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	try("cursor", cursor)
	try("cursor", int64(seen))
	try("offset", int64(seen))
	return out
}

func query(link string) string {
	u, err := url.Parse(link)
	if err != nil {
		return link
	}
	q := u.Query()
	var parts []string
	for _, k := range []string{"cursor", "offset", "count"} {
		if v := q.Get(k); v != "" {
			parts = append(parts, k+"="+v)
		}
	}
	return strings.Join(parts, " ")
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
	At     string            `json:"at"`
	Handle string            `json:"handle"`
	Pages  []json.RawMessage `json:"pages"`
	Reads  []struct {
		URL         string          `json:"url"`
		PublishedAt string          `json:"published_at"`
		Insight     json.RawMessage `json:"insight"`
	} `json:"reads"`
}

type listing struct {
	Cursor  *flex      `json:"cursor"`
	HasMore bool       `json:"has_more"`
	Items   []listItem `json:"item_list"`
}

type listItem struct {
	ID         flexID `json:"item_id"`
	CreateTime *flex  `json:"create_time"`
	PostTime   *flex  `json:"post_time"`
	InReview   bool   `json:"in_review"`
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
	if len(a.Pages) > 0 && !handlePattern.MatchString(a.Handle) {
		return raw.Collected{}, fmt.Errorf("handle %q: want the TikTok handle every Post link holds", a.Handle)
	}
	seen := map[string]bool{}
	for i, pg := range a.Pages {
		listed, err := parseList(pg, a.Handle, at)
		if err != nil {
			return raw.Collected{}, fmt.Errorf("page %d: %w", i+1, err)
		}
		for _, l := range listed {
			if !seen[l.Key] {
				seen[l.Key] = true
				c.Listed = append(c.Listed, l)
			}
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

func parseList(b []byte, handle string, at time.Time) ([]raw.Listed, error) {
	var l listing
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, fmt.Errorf("list: %w", err)
	}
	listed, _ := listPosts(b, handle, at)
	return listed, nil
}

func listPosts(b []byte, handle string, at time.Time) ([]raw.Listed, []string) {
	var out []raw.Listed
	var dropped []string
	for i, it := range listItems(b) {
		if it.ID == "" {
			dropped = append(dropped, fmt.Sprintf("list item %d: no usable item_id", i+1))
			continue
		}
		id := string(it.ID)
		if it.InReview {
			dropped = append(dropped, id+": in review")
			continue
		}
		p := raw.Listed{Platform: content.TikTok, Key: id, URL: postLink(handle, id)}
		sec, ok := it.PostTime.int64()
		if !ok || sec <= 0 {
			sec, ok = it.CreateTime.int64()
		}
		if ok && sec > 0 {
			if sec > at.Unix() {
				dropped = append(dropped, id+": not published yet (post_time after this read)")
				continue
			}
			t := time.Unix(sec, 0).UTC()
			p.PublishedAt = &t
		}
		out = append(out, p)
	}
	return out, dropped
}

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
	for len(pages) < MaxListPages {
		next, ok := nextPage(p.From, body)
		if !ok {
			break
		}
		p, err = c.b.Fetch(next)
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
		if err != nil {
			break
		}
		pages = append(pages, body)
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
	return pass.Response{Name: "list.json", Body: b.Bytes()}, nil
}

// HandleName is the .env name of the account's TikTok handle.
const HandleName = "TIKTOK_HANDLE"

var handlePattern = regexp.MustCompile(`^[A-Za-z0-9._]{1,64}$`)

func nextPage(from string, body []byte) (string, bool) {
	var l listing
	if from == "" || json.Unmarshal(body, &l) != nil || !l.HasMore {
		return "", false
	}
	cursor, ok := l.Cursor.int64()
	if !ok {
		return "", false
	}
	u, err := url.Parse(from)
	if err != nil {
		return "", false
	}
	q := u.Query()
	if q.Get("cursor") == strconv.FormatInt(cursor, 10) {
		return "", false
	}
	q.Set("cursor", strconv.FormatInt(cursor, 10))
	u.RawQuery = q.Encode()
	return u.String(), true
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
	Cursor  *flex `json:"cursor"`
	HasMore bool  `json:"has_more"`
	Items   []struct {
		ID           flexID `json:"item_id"`
		CreateTime   *flex  `json:"create_time"`
		PostTime     *flex  `json:"post_time"`
		ScheduleTime *flex  `json:"schedule_time"`
		InReview     bool   `json:"in_review"`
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
	var out []raw.Listed
	for _, it := range l.Items {
		if it.ID == "" || it.InReview {
			continue
		}
		if sched, ok := it.ScheduleTime.int64(); ok && sched > at.Unix() {
			continue
		}
		id := string(it.ID)
		p := raw.Listed{Platform: content.TikTok, Key: id, URL: postLink(handle, id)}
		sec, ok := it.PostTime.int64()
		if !ok || sec <= 0 {
			sec, ok = it.CreateTime.int64()
		}
		if ok && sec > 0 {
			t := time.Unix(sec, 0).UTC()
			p.PublishedAt = &t
		}
		out = append(out, p)
	}
	return out, nil
}

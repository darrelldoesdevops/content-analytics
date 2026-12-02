package raw

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

// PlannedWindow is how far a listed Post's publish time may be from a
// Piece's planned publish time on that Platform for the Post to be that
// Piece's, when it has no known link.
const PlannedWindow = 15 * time.Minute

// LinkSource says who gave a Post its link.
type LinkSource string

const (
	ByHand      LinkSource = "by_hand"
	PlannedTime LinkSource = "planned_time"
)

// Link is a Post's link with no number: entered with ca link, or kept by a
// pass that matched a listed Post by planned time. A later Link of the same
// Post replaces an earlier one, and a later Link of the same URL to another
// Post takes it over; all stay in the record.
type Link struct {
	Piece     content.PieceID
	Platform  content.Platform
	URL       string
	Source    LinkSource
	EnteredAt time.Time
	Path      string
}

func (l Link) Post() content.PostID { return l.Piece.Post(l.Platform) }

// By is the Link's source; an empty one is by hand.
func (l Link) By() LinkSource {
	if l.Source == "" {
		return ByHand
	}
	return l.Source
}

// Stray is a listed Post that matched no known link on its Platform: Post
// is the only Post of its own Piece outside any Batch.
type Stray struct {
	Post   content.PostID
	Listed Listed
}

// Placed is where the Stray Post should go: on the one Piece planned near
// its publish time (Matched, and Post is that Piece's), or left as it is,
// and why.
type Placed struct {
	Stray    content.PostID
	Post     content.PostID
	Piece    content.PieceID
	Platform content.Platform
	URL      string
	Matched  bool
	Note     string
}

type linkFile struct {
	Piece     string `json:"piece"`
	Platform  string `json:"platform"`
	URL       string `json:"url"`
	Source    string `json:"source,omitempty"`
	EnteredAt string `json:"entered_at"`
}

// WriteLink archives a Link as raw/link/<YYYY-MM-DD>/<entered>-<post>.json.
func WriteLink(dataDir string, l Link) (string, error) {
	source := ""
	if l.By() != ByHand {
		source = string(l.By())
	}
	b, err := json.MarshalIndent(linkFile{Piece: string(l.Piece), Platform: string(l.Platform), URL: l.URL, Source: source, EnteredAt: l.EnteredAt.In(content.Pacific).Format(enteredLayout)}, "", "  ")
	if err != nil {
		return "", err
	}
	b = append(b, '\n')
	return writeUnique(dataDir, filepath.ToSlash(filepath.Join("raw", "link",
		l.EnteredAt.In(content.Pacific).Format(time.DateOnly),
		l.EnteredAt.UTC().Format("20060102T150405.000Z")+"-"+string(l.Post())+".json")), b,
		func(rel string) error {
			_, err := ParseLink(b, rel)
			return err
		})
}

func ParseLink(b []byte, path string) (Link, error) {
	var f linkFile
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return Link{}, fmt.Errorf("%s: %w", path, err)
	}
	if f.Piece == "" {
		return Link{}, fmt.Errorf("%s: no piece", path)
	}
	platform, err := content.ParsePlatform(f.Platform)
	if err != nil {
		return Link{}, fmt.Errorf("%s: %w", path, err)
	}
	if err := CheckURL(f.URL); err != nil {
		return Link{}, fmt.Errorf("%s: %w", path, err)
	}
	entered, err := time.Parse(time.RFC3339, f.EnteredAt)
	if err != nil {
		return Link{}, fmt.Errorf("%s: entered_at: %w", path, err)
	}
	l := Link{Piece: content.PieceID(f.Piece), Platform: platform, URL: f.URL, Source: LinkSource(f.Source), EnteredAt: entered, Path: path}
	if by := l.By(); by != ByHand && by != PlannedTime {
		return Link{}, fmt.Errorf("%s: source %q (want by_hand or planned_time)", path, f.Source)
	}
	l.Source = l.By()
	return l, nil
}

func settleLinks(posts []content.Post, links []Link) {
	latest := map[content.PostID]Link{}
	for _, l := range links {
		if old, ok := latest[l.Post()]; !ok || !l.EnteredAt.Before(old.EnteredAt) {
			latest[l.Post()] = l
		}
	}
	holder := map[string]int{}
	for i, p := range posts {
		l, ok := latest[p.ID]
		if !ok || p.URL != l.URL {
			continue
		}
		key := LinkKey(p.URL)
		j, taken := holder[key]
		if !taken {
			holder[key] = i
			continue
		}
		if latest[posts[j].ID].EnteredAt.Before(l.EnteredAt) {
			posts[j].URL, holder[key] = "", i
		} else {
			posts[i].URL = ""
		}
	}
}

func linkedPosts(posts []content.Post, links []Link) ([]content.Post, []entered) {
	known := map[content.PostID]bool{}
	pieces := map[content.PieceID]content.Post{}
	for _, p := range posts {
		known[p.ID] = true
		if _, ok := pieces[p.Piece]; !ok {
			pieces[p.Piece] = p
		}
	}
	var added []content.Post
	var updates []entered
	for _, l := range links {
		id := l.Post()
		if sibling, ok := pieces[l.Piece]; ok && !known[id] {
			known[id] = true
			added = append(added, content.Post{ID: id, Piece: l.Piece, Batch: sibling.Batch, PieceName: sibling.PieceName, Platform: l.Platform})
		}
		updates = append(updates, entered{at: l.EnteredAt, post: id, url: l.URL})
	}
	return added, updates
}

// PlaceStrays works out where a pass should place each Piece of its own made
// from a listed Post: on the one unlinked Piece on its Platform planned
// within PlannedWindow of its publish time (Matched), for the pass to record
// as a planned_time Link, or left as it is, with why. Loading the record
// never matches by time; only a recorded Link moves a listed Post.
func PlaceStrays(set Set) []Placed {
	posts := slices.Clone(set.Posts)
	typed := map[content.PostID]bool{}
	for _, r := range set.Reads {
		if strings.HasPrefix(r.Path, "raw/manual/") {
			typed[r.Post] = true
		}
	}
	var out []Placed
	for _, s := range set.Strays {
		own := Placed{Stray: s.Post, Post: s.Post, Platform: s.Listed.Platform, URL: s.Listed.URL}
		if typed[s.Post] {
			own.Note = "its own Piece outside any Batch: it has typed reads; link it with ca link to move them"
			out = append(out, own)
			continue
		}
		i, note := byPlannedTime(posts, s.Listed)
		if i < 0 {
			own.Note = "its own Piece outside any Batch: " + note
			out = append(out, own)
			continue
		}
		posts[i].URL = s.Listed.URL
		out = append(out, Placed{Stray: s.Post, Post: posts[i].ID, Piece: posts[i].Piece, Platform: posts[i].Platform, URL: s.Listed.URL, Matched: true, Note: "matched by planned time: " + note})
	}
	return out
}

// Moves are the pairs {from, to} of Posts a recorded Link moved reads
// between: the Piece of its own a listing made of the Link's URL, and a Post
// that held the URL by an earlier planned_time Link. A read may replace one
// of another Post only along such a pair.
func Moves(listed []Listed, links []Link) map[[2]content.PostID]bool {
	out := map[[2]content.PostID]bool{}
	for _, l := range links {
		key := LinkKey(l.URL)
		for _, s := range listed {
			if s.Platform == l.Platform && LinkKey(s.URL) == key {
				out[[2]content.PostID{content.NewPieceID("", string(s.Platform)+alnum(s.Key)).Post(s.Platform), l.Post()}] = true
			}
		}
		for _, m := range links {
			if m.By() == PlannedTime && m.Platform == l.Platform && m.Post() != l.Post() && LinkKey(m.URL) == key && m.EnteredAt.Before(l.EnteredAt) {
				out[[2]content.PostID{m.Post(), l.Post()}] = true
			}
		}
	}
	return out
}

// PlatformOf is the Platform a link's host names, if it names one.
func PlatformOf(link string) (content.Platform, bool) {
	host := strings.SplitN(strings.TrimPrefix(LinkKey(link), "m."), "/", 2)[0]
	for _, p := range []struct {
		host     string
		platform content.Platform
	}{{"youtube.com", content.YouTube}, {"youtu.be", content.YouTube}, {"tiktok.com", content.TikTok}, {"instagram.com", content.Instagram}} {
		if host == p.host || strings.HasSuffix(host, "."+p.host) {
			return p.platform, true
		}
	}
	return "", false
}

func byPlannedTime(posts []content.Post, l Listed) (int, string) {
	if l.PublishedAt == nil {
		return -1, "the Platform gave no publish time to match a planned one"
	}
	var near []int
	for i, p := range posts {
		if p.Platform != l.Platform || p.URL != "" || p.Planned == nil {
			continue
		}
		if d := p.Planned.Sub(*l.PublishedAt); d <= PlannedWindow && d >= -PlannedWindow {
			near = append(near, i)
		}
	}
	when := pacific(*l.PublishedAt)
	switch len(near) {
	case 0:
		return -1, fmt.Sprintf("no Piece on %s planned within 15 minutes of %s", l.Platform, when)
	case 1:
		p := posts[near[0]]
		return near[0], fmt.Sprintf("planned %s, published %s", pacific(*p.Planned), when)
	}
	var names []string
	for _, i := range near {
		names = append(names, string(posts[i].Piece))
	}
	return -1, fmt.Sprintf("%d Pieces on %s planned within 15 minutes of %s: %s", len(near), l.Platform, when, strings.Join(names, ", "))
}

func pacific(t time.Time) string { return t.In(content.Pacific).Format("2006-01-02 15:04") + " PT" }

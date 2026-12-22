package main

import (
	"encoding/json"
	"errors"
	"flag"
	"regexp"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/instagram"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func init() {
	addCommand("due", command{
		synopsis: "ca due --browser [--json]",
		note:     "due --browser lists, read-only, each Check-in due now whose numbers only a signed-in browser shows (TikTok; Instagram profile activity and watch time), with its link, limit and the ca read command to fill in",
		line:     40,
		noteLine: 50,
		run: func(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
			return due(fs, data, args, out, now())
		},
	})
}

var collectedByAPI = map[content.Platform][]content.Metric{content.TikTok: nil, content.Instagram: instagram.Numbers()}

type browserRead struct {
	Piece       string   `json:"piece"`
	Platform    string   `json:"platform"`
	Post        string   `json:"post"`
	CheckIn     string   `json:"check_in"`
	Link        string   `json:"link"`
	PublishedAt string   `json:"published_at,omitempty"`
	PlannedAt   string   `json:"planned_at,omitempty"`
	Limit       string   `json:"limit"`
	Late        string   `json:"late,omitempty"`
	LateUntil   string   `json:"late_until,omitempty"`
	Numbers     []string `json:"numbers"`
	Command     string   `json:"command"`
}

func due(fs *flag.FlagSet, data *string, args []string, out *printer, now time.Time) error {
	browser := fs.Bool("browser", false, "list the due numbers only a signed-in browser shows")
	asJSON := fs.Bool("json", false, "print the list as JSON")
	if _, err := parse(fs, args, 0); err != nil {
		return err
	}
	if !*browser {
		return errors.New("ca due lists browser reads only so far: run ca due --browser")
	}
	db, err := store.Open(*data)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	set, err := store.LoadSet(db)
	if err != nil {
		return err
	}
	wanted := pass.BrowserReads(set, collectedByAPI, now)
	reads := make([]browserRead, len(wanted))
	for i, w := range wanted {
		reads[i] = toBrowserRead(w)
	}
	if *asJSON {
		b, err := json.MarshalIndent(reads, "", "  ")
		out.printf("%s\n", b)
		return err
	}
	at := now.In(content.Pacific).Format("Mon Jan 2 15:04")
	switch len(reads) {
	case 0:
		out.printf("no browser reads due at %s PT\n", at)
		return nil
	case 1:
		out.printf("1 browser read due at %s PT\n", at)
	default:
		out.printf("%d browser reads due at %s PT, most urgent first\n", len(reads), at)
	}
	for i, r := range wanted {
		published := "planned for " + clock(r.Post.Planned) + " PT, not confirmed"
		if r.Post.Published != nil {
			published = clock(r.Post.Published) + " PT"
		}
		limit, until, late := r.Limit(), r.Ends(), ""
		lines := [][2]string{
			{"open", reads[i].Link},
			{"published", published},
			{"numbers", strings.Join(reads[i].Numbers, " ")},
			{"limit", clock(&limit) + " PT"},
		}
		if reads[i].Late != "" {
			late = ", " + reads[i].Late
			lines = append(lines, [2]string{"until", clock(&until) + " PT, as a late read"})
		}
		out.printf("\n%s %s %s%s\n", r.Post.Piece, r.Post.Platform, r.CheckIn.Name, late)
		for _, line := range append(lines, [2]string{"record", reads[i].Command}) {
			out.printf("  %-10s%s\n", line[0], line[1])
		}
	}
	return nil
}

var tiktokVideo = regexp.MustCompile(`/video/(\d+)`)

func toBrowserRead(w pass.Wanted) browserRead {
	p := w.Post
	r := browserRead{Piece: string(p.Piece), Platform: string(p.Platform), Post: string(p.ID), CheckIn: w.CheckIn.Name, Link: p.URL, Limit: rfc3339(w.Limit())}
	if w.PastLimitHours != nil {
		r.Late, r.LateUntil = content.LateMark(*w.PastLimitHours), rfc3339(w.Ends())
	}
	if m := tiktokVideo.FindStringSubmatch(p.URL); p.Platform == content.TikTok && m != nil {
		r.Link = "https://www.tiktok.com/tiktokstudio/analytics/" + m[1]
	}
	cmd := []string{"ca read", r.Piece, r.Platform}
	for _, m := range w.Numbers {
		r.Numbers = append(r.Numbers, string(m))
		cmd = append(cmd, "--"+strings.ReplaceAll(string(m), "_", "-")+" N")
	}
	published := "TIME"
	switch {
	case p.Published != nil:
		r.PublishedAt = rfc3339(*p.Published)
		published = r.PublishedAt
	case p.Planned != nil:
		r.PlannedAt = rfc3339(*p.Planned)
	}
	r.Command = strings.Join(append(cmd, "--published-at "+published), " ")
	return r
}

func rfc3339(t time.Time) string { return t.In(content.Pacific).Format(time.RFC3339) }

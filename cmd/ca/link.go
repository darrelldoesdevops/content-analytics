package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

func init() {
	addCommand("link", command{
		synopsis: "ca link <piece> <platform> <url> [--no-push]",
		note:     "link gives a Post its link with no number; a listed Post with that link is then that Post, and a Piece an earlier pass made of it is merged in. A pass links a listed Post with no known link to the one Piece on its Platform planned within 15 minutes of its publish time; link overrides that",
		line:     60,
		noteLine: 40,
		run: func(fs *flag.FlagSet, data *string, args []string, out *printer, now func() time.Time) error {
			return link(fs, data, args, out, now())
		},
	})
}

func link(fs *flag.FlagSet, data *string, args []string, out *printer, now time.Time) error {
	noPush := fs.Bool("no-push", false, noPushUsage)
	pos, err := parse(fs, args, 3)
	if err != nil {
		return err
	}
	platform, err := content.ParsePlatform(pos[1])
	if err != nil {
		return err
	}
	if err := raw.CheckURL(pos[2]); err != nil {
		return err
	}
	if of, ok := raw.PlatformOf(pos[2]); ok && of != platform {
		return fmt.Errorf("%s is a %s link, not %s", pos[2], of, platform)
	}
	return locked(*data, "link", func() error { return linkLocked(*data, pos[0], platform, pos[2], !*noPush, out, now) })
}

func linkLocked(data, piece string, platform content.Platform, url string, push bool, out *printer, now time.Time) error {
	set, err := loadRecord(data)
	if err != nil {
		return err
	}
	l := raw.Link{Platform: platform, URL: url, EnteredAt: now}
	if l.Piece, err = resolvePiece(set.Posts, piece); err != nil {
		return err
	}
	post := l.Post()
	key := raw.LinkKey(url)
	from := map[content.PostID]bool{}
	for _, p := range set.Posts {
		if p.URL == "" || raw.LinkKey(p.URL) != key {
			continue
		}
		switch {
		case p.ID == post:
			out.printf("%s already links %s; recording it by hand\n", post, p.URL)
		case p.Platform == platform && byPlannedTime(set.Links, p):
			out.printf("%s takes the link from %s, which a pass matched by planned time\n", post, p.ID)
			from[p.ID] = true
		case p.Batch != "" || p.Platform != platform:
			return fmt.Errorf("%s is already %s's link; link %s to its own link first", url, p.ID, p.ID)
		default:
			from[p.ID] = true
		}
	}

	rel, err := raw.WriteLink(data, l)
	if err != nil {
		return err
	}
	archived := []string{rel}
	for _, r := range set.Reads {
		if !from[r.Post] || !strings.HasPrefix(r.Path, "raw/manual/") {
			continue
		}
		stray := r.Post
		moved, err := raw.WriteManual(data, movedEntry(l.Piece, platform, r), now)
		if err != nil {
			for _, a := range archived {
				_ = os.Remove(filepath.Join(data, filepath.FromSlash(a)))
			}
			return err
		}
		archived = append(archived, moved)
		out.printf("moved %s from %s to %s as %s, which replaces it\n", r.Path, stray, post, moved)
	}
	out.printf("linked %s to %s\n", post, url)
	if err := record(out, data, push, "link "+string(post), now, archived...); err != nil {
		return err
	}
	return show(out, data, string(post), now)
}

func byPlannedTime(links []raw.Link, p content.Post) bool {
	var latest raw.Link
	for _, l := range links {
		if l.Post() == p.ID && !l.EnteredAt.Before(latest.EnteredAt) {
			latest = l
		}
	}
	return latest.By() == raw.PlannedTime && latest.URL == p.URL
}

func movedEntry(piece content.PieceID, platform content.Platform, r raw.Read) raw.Entry {
	e := raw.Entry{Piece: piece, Platform: platform, ReadAt: r.ReadAt, Source: r.Source, PublishedAt: r.PublishedAt, URL: r.URL, Replaces: r.Path, Numbers: r.Numbers}
	if r.Kind == content.Daily {
		y, m, d := r.AsOf.In(content.Pacific).Date()
		day := time.Date(y, m, d, 0, 0, 0, 0, content.Pacific)
		e.DailyThrough = &day
	}
	return e
}

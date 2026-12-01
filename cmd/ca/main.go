// Command ca records the channel's numbers and rebuilds the store from Raw reads.
//
//	ca import-sheet <sheet.csv> --batch <batch>   copy a batch sheet into data/raw and rebuild
//	ca read <piece> <platform> --views N ...      save a reading typed by hand and rebuild
//	ca rebuild                                    rebuild data/store.sqlite from data/raw
//	ca show [batch|piece|post]                    list Check-ins and what has been read
//
// Every command takes --data (default "data").
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, time.Now); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "ca:", err)
		os.Exit(1)
	}
}

const usage = `usage:
  ca import-sheet <sheet.csv> --batch <batch>
  ca read <piece> <platform> --views N [--likes N ...] [--at TIME] [--through YYYY-MM-DD] [--source manual|studio_export|api] [--published-at TIME]
  ca rebuild
  ca show [batch|piece|post]
every command takes --data DIR (default "data"); times are RFC 3339 or "YYYY-MM-DD HH:MM" Pacific`

// printer keeps the first write error so output code can stay linear.
type printer struct {
	w   io.Writer
	err error
}

func (p *printer) printf(format string, args ...any) {
	if p.err == nil {
		_, p.err = fmt.Fprintf(p.w, format, args...)
	}
}

func run(args []string, w io.Writer, now func() time.Time) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	out := &printer{w: w}
	cmd, args := args[0], args[1:]
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	data := fs.String("data", "data", "data directory")
	var err error
	switch cmd {
	case "import-sheet":
		err = importSheet(fs, data, args, out, now())
	case "read":
		err = read(fs, data, args, out, now())
	case "rebuild":
		if _, err = parse(fs, args, 0); err == nil {
			err = rebuild(out, *data)
		}
	case "show":
		var pos []string
		if pos, err = parseUpTo(fs, args, 1); err == nil {
			err = show(out, *data, strings.Join(pos, ""), now())
		}
	default:
		err = errors.New(usage)
	}
	if err != nil {
		return err
	}
	return out.err
}

// parse accepts flags before or after the positional arguments.
func parse(fs *flag.FlagSet, args []string, want int) ([]string, error) {
	pos, err := parseUpTo(fs, args, want)
	if err == nil && len(pos) != want {
		err = fmt.Errorf("%s takes %d argument(s)\n%s", fs.Name(), want, usage)
	}
	return pos, err
}

func parseUpTo(fs *flag.FlagSet, args []string, most int) ([]string, error) {
	var pos []string
	for len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		pos, args = append(pos, args[0]), args[1:]
	}
	if err := fs.Parse(args); err != nil {
		return nil, fmt.Errorf("%w\n%s", err, usage)
	}
	pos = append(pos, fs.Args()...)
	if len(pos) > most {
		return nil, fmt.Errorf("%s takes at most %d argument(s)\n%s", fs.Name(), most, usage)
	}
	return pos, nil
}

func importSheet(fs *flag.FlagSet, data *string, args []string, out *printer, now time.Time) error {
	batch := fs.String("batch", "", "batch name, for example sc01")
	pos, err := parse(fs, args, 1)
	if err != nil {
		return err
	}
	if *batch == "" {
		return errors.New("import-sheet needs --batch")
	}
	rel, copied, err := raw.ImportSheet(*data, pos[0], *batch, now)
	if err != nil {
		return err
	}
	if copied {
		out.printf("copied %s\n", rel)
	} else {
		out.printf("already imported as %s\n", rel)
	}
	return rebuild(out, *data)
}

func read(fs *flag.FlagSet, data *string, args []string, out *printer, now time.Time) error {
	at := fs.String("at", "", "when the numbers were read (default now)")
	through := fs.String("through", "", "last Pacific day a daily bucket covers; makes this a daily reading")
	source := fs.String("source", string(content.Manual), "manual, studio_export or api")
	published := fs.String("published-at", "", "the Post's actual publish time, if known")
	var nums content.Numbers
	for _, m := range content.Metrics() {
		name := strings.ReplaceAll(string(m.Name), "_", "-")
		fs.Func(name, m.Meaning, func(s string) error {
			v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
			if err != nil || v < 0 {
				return fmt.Errorf("--%s %q is not a number", name, s)
			}
			nums.Set(m.Name, v)
			return nil
		})
	}
	pos, err := parse(fs, args, 2)
	if err != nil {
		return err
	}
	platform, err := content.ParsePlatform(pos[1])
	if err != nil {
		return err
	}
	e := raw.Entry{Piece: content.PieceID(pos[0]), Platform: platform, ReadAt: now, Numbers: nums}
	if e.Source, err = content.ParseSource(*source); err != nil {
		return err
	}
	if *at != "" {
		if e.ReadAt, err = parseTime(*at); err != nil {
			return fmt.Errorf("--at: %w", err)
		}
		if e.ReadAt.After(now.Add(5 * time.Minute)) {
			return fmt.Errorf("--at %s is in the future", *at)
		}
	}
	if *through != "" {
		day, err := time.ParseInLocation(time.DateOnly, *through, content.Pacific)
		if err != nil {
			return fmt.Errorf("--through: %w", err)
		}
		e.Through = &day
	}
	if *published != "" {
		t, err := parseTime(*published)
		if err != nil {
			return fmt.Errorf("--published-at: %w", err)
		}
		e.PublishedAt = &t
	}
	if nums.Len() == 0 {
		return errors.New("give at least one number, for example --views 1234")
	}

	set, err := raw.Load(*data)
	if err != nil {
		return err
	}
	post := e.Piece.Post(platform)
	p, ok := findPost(set.Posts, post)
	if !ok {
		return fmt.Errorf("no Post %s; known pieces: %s", post, knownPieces(set.Posts))
	}
	for m := range nums.All() {
		if !platform.Has(m) {
			out.printf("note: %s is not listed for %s; it is kept anyway\n", m, platform)
		}
	}
	warnJustBeforeDue(out, p, e)
	rel, err := raw.WriteManual(*data, e, now)
	if err != nil {
		return err
	}
	out.printf("wrote %s (%d numbers; any not due at a Check-in stay in the numbers table)\n", rel, nums.Len())
	if err := rebuild(out, *data); err != nil {
		return err
	}
	return show(out, *data, string(post), now)
}

func findPost(posts []content.Post, id content.PostID) (content.Post, bool) {
	for _, p := range posts {
		if p.ID == id {
			return p, true
		}
	}
	return content.Post{}, false
}

// warnJustBeforeDue flags a read taken shortly before a Check-in's age: it
// counts only for an earlier Check-in, so the due one still needs a read.
func warnJustBeforeDue(out *printer, p content.Post, e raw.Entry) {
	if e.PublishedAt != nil {
		p.Published = e.PublishedAt
	}
	origin, _ := p.AgeOrigin()
	if origin == nil {
		return
	}
	asOf := e.ReadAt
	if e.Through != nil {
		asOf = content.EndOfDay(*e.Through)
	}
	for _, c := range content.CheckIns {
		due := origin.Add(c.Age)
		if early := due.Sub(asOf); early > 0 && early <= 3*time.Hour {
			out.printf("note: this read is %s before the %s Check-in (due %s), so it does not count for %s; read again at or after that time\n",
				strings.TrimSuffix(early.Round(time.Minute).String(), "0s"), c.Name, clock(&due), c.Name)
		}
	}
}

func knownPieces(posts []content.Post) string {
	var names []string
	seen := map[content.PieceID]bool{}
	for _, p := range posts {
		if !seen[p.Piece] {
			seen[p.Piece] = true
			names = append(names, string(p.Piece))
		}
	}
	if len(names) == 0 {
		return "none (run ca import-sheet first)"
	}
	return strings.Join(names, ", ")
}

func parseTime(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	for _, layout := range []string{"2006-01-02 15:04", "2006-01-02T15:04"} {
		if t, err := time.ParseInLocation(layout, s, content.Pacific); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("%q: want RFC 3339 or YYYY-MM-DD HH:MM (Pacific)", s)
}

func rebuild(out *printer, data string) error {
	sum, err := store.Rebuild(data)
	if err != nil {
		return err
	}
	out.printf("rebuilt store: %d posts, %d numbers, %d observations read\n", sum.Posts, sum.Numbers, sum.Observed)
	return nil
}

func show(out *printer, data, filter string, now time.Time) error {
	db, err := store.Open(data)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	posts, err := store.Posts(db, filter)
	if err != nil {
		return err
	}
	if len(posts) == 0 {
		return fmt.Errorf("no posts match %q", filter)
	}

	tw := tabwriter.NewWriter(out.w, 0, 0, 2, ' ', 0)
	table := &printer{w: tw}
	table.printf("\nPOST\tCHECK-IN\tDUE (PT)\tSTATUS\tVIEWS\tVIEWS AGE\tREAD\n")
	detail := make([][]store.ObservationRow, len(posts))
	for i, p := range posts {
		if detail[i], err = store.Observations(db, p.ID); err != nil {
			return err
		}
		for _, c := range content.CheckIns {
			table.printf("%s\n", summaryLine(p.ID, c.Name, detail[i], now))
		}
	}
	if err := flush(tw, table); err != nil {
		return err
	}
	if len(posts) > len(content.Platforms) {
		return nil
	}

	for i, p := range posts {
		origin := "no publish time"
		if p.Origin != nil {
			when := p.Origin.In(content.Pacific).Format("Mon Jan 2 15:04 MST")
			origin = "published " + when
			if p.AgeFrom == string(content.FromPlanned) {
				origin = "planned for " + when + "; ages count from this until --published-at is given"
			}
		}
		out.printf("\n%s  %s  %s\n", p.ID, p.URL, origin)
		tw := tabwriter.NewWriter(out.w, 0, 0, 2, ' ', 0)
		table := &printer{w: tw}
		table.printf("  CHECK-IN\tMETRIC\tVALUE\tREAD AT (PT)\tAGE\tKIND\tSOURCE\n")
		read := 0
		for _, o := range detail[i] {
			if o.Status != string(content.Read) {
				continue
			}
			read++
			table.printf("  %s\t%s\t%s\t%s\t%s\t%s\t%s\n", o.CheckIn, o.Metric, number(o.Value), clock(o.ReadAt), hours(o.Age), o.Kind, o.Source)
		}
		if read == 0 {
			table.printf("  (nothing read yet)\n")
		}
		if err := flush(tw, table); err != nil {
			return err
		}
	}
	return nil
}

func flush(tw *tabwriter.Writer, p *printer) error {
	if p.err != nil {
		return p.err
	}
	return tw.Flush()
}

func summaryLine(post, checkIn string, obs []store.ObservationRow, now time.Time) string {
	var read, exists int
	views, viewsAge := "—", "—"
	var due *time.Time
	for _, o := range obs {
		if o.CheckIn != checkIn {
			continue
		}
		due = o.Due
		if o.Status != string(content.NotOnPlatform) {
			exists++
		}
		if o.Status == string(content.Read) {
			read++
			if o.Metric == "views" {
				views, viewsAge = number(o.Value), hours(o.Age)
			}
		}
	}
	status := "upcoming"
	switch {
	case due == nil:
		status = "no publish time"
	case read == exists:
		status = "read"
	case read > 0:
		status = "partial"
	case !now.Before(*due):
		status = "due"
	}
	return fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%d/%d", post, checkIn, clock(due), status, views, viewsAge, read, exists)
}

func clock(t *time.Time) string {
	if t == nil {
		return "—"
	}
	return t.In(content.Pacific).Format("Mon Jan 2 15:04")
}

func number(v *float64) string {
	if v == nil {
		return "—"
	}
	return strconv.FormatFloat(*v, 'f', -1, 64)
}

func hours(h *float64) string {
	if h == nil {
		return "—"
	}
	return strconv.FormatFloat(*h, 'f', 1, 64) + "h"
}

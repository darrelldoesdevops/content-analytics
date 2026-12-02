// Command ca records the channel's numbers in the store, the record, and
// works out what is derived from them.
package main

import (
	"bytes"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/datarepo"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

var startClock = func() (func() time.Time, error) { return time.Now, nil }

var passFlags []func(fs *flag.FlagSet) func() ([]pass.Collector, error)

func main() {
	now, err := startClock()
	if err == nil {
		err = run(os.Args[1:], os.Stdout, now)
	}
	if errors.Is(err, flag.ErrHelp) {
		_, _ = fmt.Fprintln(os.Stdout, strings.TrimPrefix(err.Error(), flag.ErrHelp.Error()+"\n"))
		return
	}
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "ca:", err)
		os.Exit(1)
	}
}

var usage = `usage:
  ca pass [--no-push]
  ca import-sheet <sheet.csv> --batch <batch> [--no-push]
  ca read <piece> <platform> --views N [--likes N ...] [--at TIME] [--through YYYY-MM-DD] [--source manual|studio_export|api] [--published-at TIME] [--url LINK] [--replaces RAW-PATH] [--no-push]
  ca due --browser [--json]
  ca register <batch folder|pieces.json> [--labels labels.yaml] [--no-push]
  ca link <piece> <platform> <url> [--no-push]
  ca recompute [--no-push]
  ca restore [--force]
  ca rebuild [--force] [--no-push]
  ca show [batch|piece|post]
  ca serve [--port N]
every command takes --data DIR (default "data"); times are RFC 3339 or "YYYY-MM-DD HH:MM" Pacific
store.sqlite is the record: pass, import-sheet, read, register and link insert rows, recompute, write DIR/store.sql and, when DIR is a git clone, commit it with the archived files and push; --no-push only commits
recompute works out observations, Baselines, Multiples and Check-in status again after a fix by SQL, then commits store.sql like any write
restore makes store.sqlite from store.sql; rebuild imports the archive under DIR/raw/ into a new store (the one-time import, and the second recovery path)
pass: the first pass of a Pacific day is the full pass; later ones retry skipped sources and read only Check-ins newly due or closing before 9:00 tomorrow
link gives a Post its link with no number; a listed Post with that link is then that Post, and a Piece an earlier pass made of it is merged in. A pass links a listed Post with no known link to the one Piece on its Platform planned within 15 minutes of its publish time; link overrides that
due --browser lists, read-only, each Check-in due now whose numbers only a signed-in browser shows (TikTok; Instagram profile activity and watch time), with its link, limit and the ca read command to fill in
serve answers the decision page's screens as JSON on 127.0.0.1 only (default port 8047), reading store.sqlite and never writing it: /api/home and /api/pieces/{piece}
launchd/install.sh installs the LaunchAgent that starts pass every day; launchd/install.sh remove removes it`

func locked(data, command string, f func() error) error {
	unlock, err := datarepo.Lock(data, "ca "+command)
	if err != nil {
		return err
	}
	defer unlock()
	return f()
}

const noPushUsage = "commit store.sql and the archived response in --data but do not push it"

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
	if cmd == "-h" || cmd == "--help" || cmd == "help" {
		out.printf("%s\n", usage)
		return out.err
	}
	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	data := fs.String("data", "data", "data directory")
	var err error
	switch cmd {
	case "pass":
		err = runPass(fs, data, args, out, now)
	case "import-sheet":
		err = importSheet(fs, data, args, out, now())
	case "read":
		err = read(fs, data, args, out, now())
	case "due":
		err = due(fs, data, args, out, now())
	case "register":
		err = register(fs, data, args, out, now())
	case "link":
		err = link(fs, data, args, out, now())
	case "recompute":
		noPush := fs.Bool("no-push", false, "commit store.sql in --data but do not push it")
		if _, err = parse(fs, args, 0); err == nil {
			err = locked(*data, "recompute", func() error { return recompute(out, *data, !*noPush, now()) })
		}
	case "restore":
		force := fs.Bool("force", false, "restore even when store.sqlite holds rows store.sql lacks")
		if _, err = parse(fs, args, 0); err == nil {
			err = locked(*data, "restore", func() error { return restore(out, *data, *force) })
		}
	case "rebuild":
		force := fs.Bool("force", false, "replace a store that already holds the record")
		noPush := fs.Bool("no-push", false, "commit store.sql in --data but do not push it")
		if _, err = parse(fs, args, 0); err == nil {
			err = locked(*data, "rebuild", func() error { return rebuildFromArchive(out, *data, *force, !*noPush, now()) })
		}
	case "serve":
		err = serve(fs, data, args, out, now)
	case "show":
		var pos []string
		if pos, err = parseInterspersed(fs, args, 1); err == nil {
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

func parse(fs *flag.FlagSet, args []string, want int) ([]string, error) {
	pos, err := parseInterspersed(fs, args, want)
	if err == nil && len(pos) != want {
		err = fmt.Errorf("%s takes %d argument(s)\n%s", fs.Name(), want, usage)
	}
	return pos, err
}

func parseInterspersed(fs *flag.FlagSet, args []string, most int) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, fmt.Errorf("%w\n%s", err, usage)
		}
		if args = fs.Args(); len(args) == 0 {
			break
		}
		pos, args = append(pos, args[0]), args[1:]
	}
	if len(pos) > most {
		hint := ""
		for _, p := range pos {
			if strings.Contains(p, ":") {
				hint = "; quote a time that has a space in it, for example --at \"2026-12-03 17:05\""
			}
		}
		return nil, fmt.Errorf("%s takes at most %d argument(s), got %q%s\n%s", fs.Name(), most, pos, hint, usage)
	}
	return pos, nil
}

func importSheet(fs *flag.FlagSet, data *string, args []string, out *printer, now time.Time) error {
	batch := fs.String("batch", "", "batch name, for example sc01")
	noPush := fs.Bool("no-push", false, noPushUsage)
	pos, err := parse(fs, args, 1)
	if err != nil {
		return err
	}
	if *batch == "" {
		return errors.New("import-sheet needs --batch")
	}
	return locked(*data, "import-sheet", func() error { return importSheetLocked(*data, pos[0], *batch, !*noPush, out, now) })
}

func importSheetLocked(data, sheet, batch string, push bool, out *printer, now time.Time) error {
	rel, copied, err := raw.ImportSheet(data, sheet, batch, now)
	if err != nil {
		return err
	}
	var archived []string
	if copied {
		out.printf("copied %s\n", rel)
		archived = append(archived, rel)
	} else {
		out.printf("already imported as %s\n", rel)
	}
	return record(out, data, push, "import-sheet "+batch, now, archived...)
}

func save(out *printer, data string, push bool, message string, paths ...string) error {
	line, err := datarepo.Save(data, message, push, paths...)
	if err != nil {
		return fmt.Errorf("%s is written but not committed in %s: %w", strings.Join(paths, ", "), data, err)
	}
	if line != "" {
		out.printf("%s\n", line)
	}
	return nil
}

func read(fs *flag.FlagSet, data *string, args []string, out *printer, now time.Time) error {
	at := fs.String("at", "", "when the numbers were read (default now)")
	through := fs.String("through", "", "last Pacific day a daily bucket covers; makes this a daily bucket")
	source := fs.String("source", string(content.Manual), "manual, studio_export or api")
	published := fs.String("published-at", "", "the Post's actual publish time, if known")
	link := fs.String("url", "", "the Post's current link, for example after a re-upload")
	replaces := fs.String("replaces", "", "archived path (raw/manual/...) of an earlier typed Raw read this one replaces")
	noPush := fs.Bool("no-push", false, noPushUsage)
	var nums content.Numbers
	for _, m := range content.Metrics() {
		name := strings.ReplaceAll(string(m.Name), "_", "-")
		fs.Func(name, m.Meaning, func(s string) error {
			v, ok, err := raw.ParseNumber(s)
			if err != nil || !ok {
				return fmt.Errorf("--%s %q is not a number", name, s)
			}
			if m.Unit == "count" && v != math.Trunc(v) {
				return fmt.Errorf("--%s %s: a count is a whole number", name, s)
			}
			nums.Set(m.Name, v)
			return nil
		})
	}
	pos, err := parse(fs, args, 2)
	if err != nil {
		return fmt.Errorf("%w\n%s", err, metricFlags())
	}
	platform, err := content.ParsePlatform(pos[1])
	if err != nil {
		return err
	}
	e := raw.Entry{Platform: platform, ReadAt: now, Numbers: nums, URL: *link, Replaces: *replaces}
	if e.URL != "" {
		if err := raw.CheckURL(e.URL); err != nil {
			return fmt.Errorf("--%w", err)
		}
	}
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
		e.DailyThrough = &day
	}
	if *published != "" {
		t, err := parseTime(*published)
		if err != nil {
			return fmt.Errorf("--published-at: %w", err)
		}
		e.PublishedAt = &t
	}
	if nums.Len() == 0 {
		return fmt.Errorf("give at least one number, for example --views 1234\n%s", metricFlags())
	}
	return locked(*data, "read", func() error { return readLocked(*data, pos[0], e, nums, !*noPush, out, now) })
}

func readLocked(data, piece string, e raw.Entry, nums content.Numbers, push bool, out *printer, now time.Time) error {
	platform := e.Platform

	set, err := loadRecord(data)
	if err != nil {
		return err
	}
	if e.Piece, err = resolvePiece(set.Posts, piece); err != nil {
		return err
	}
	post := e.Piece.Post(platform)
	p, ok := findPost(set.Posts, post)
	if !ok {
		return fmt.Errorf("no Post %s in any imported sheet", post)
	}
	if e.Replaces != "" {
		old, err := replacedRead(set.Reads, e.Replaces, post)
		if err != nil {
			return err
		}
		if e.PublishedAt == nil {
			e.PublishedAt = old.PublishedAt
		}
		if e.URL == "" {
			e.URL = old.URL
		}
	}
	if err := checkAfterPublish(p, e); err != nil {
		return err
	}
	for m := range nums.All() {
		if !platform.Has(m) {
			out.printf("note: %s is not listed for %s; it is kept anyway\n", m, platform)
		}
	}
	warnJustBeforeDue(out, p, e)
	rel, err := raw.WriteManual(data, e, now)
	if err != nil {
		return err
	}
	out.printf("wrote %s with %d number(s); any that serve no Check-in stay in the numbers table\n", rel, nums.Len())
	if err := record(out, data, push, "read "+string(post), now, rel); err != nil {
		return err
	}
	if err := warnAlreadyServed(out, data, rel, nums); err != nil {
		return err
	}
	return show(out, data, string(post), now)
}

func metricFlags() string {
	var b strings.Builder
	b.WriteString("numbers (leave out any you did not read):\n")
	for _, m := range content.Metrics() {
		var on []string
		for _, p := range m.On {
			on = append(on, string(p))
		}
		fmt.Fprintf(&b, "  --%-46s %-8s %s\n", strings.ReplaceAll(string(m.Name), "_", "-"), m.Unit, strings.Join(on, " "))
	}
	b.WriteString("other flags: --at TIME, --through YYYY-MM-DD (daily bucket), --source manual|studio_export|api, --published-at TIME, --url LINK, --replaces RAW-PATH, --no-push")
	return b.String()
}

func resolvePiece(posts []content.Post, arg string) (content.PieceID, error) {
	var byName []content.PieceID
	seen := map[content.PieceID]bool{}
	for _, p := range posts {
		if strings.EqualFold(string(p.Piece), arg) {
			return p.Piece, nil
		}
		if strings.EqualFold(p.PieceName, arg) && !seen[p.Piece] {
			seen[p.Piece] = true
			byName = append(byName, p.Piece)
		}
	}
	if len(byName) == 1 {
		return byName[0], nil
	}
	return "", fmt.Errorf("no single Piece %q; known pieces: %s", arg, knownPieces(posts))
}

func findPost(posts []content.Post, id content.PostID) (content.Post, bool) {
	for _, p := range posts {
		if p.ID == id {
			return p, true
		}
	}
	return content.Post{}, false
}

func replacedRead(reads []raw.Read, path string, post content.PostID) (raw.Read, error) {
	if !strings.HasPrefix(path, "raw/manual/") {
		return raw.Read{}, fmt.Errorf("--replaces %s: only a manual Raw read (raw/manual/...) can be replaced", path)
	}
	for _, r := range reads {
		if r.Path == path {
			if r.Post != post {
				return raw.Read{}, fmt.Errorf("--replaces %s is a read of %s, not %s", path, r.Post, post)
			}
			return r, nil
		}
	}
	return raw.Read{}, fmt.Errorf("--replaces %s: no such Raw read (or it was already replaced)", path)
}

func checkAfterPublish(p content.Post, e raw.Entry) error {
	if e.PublishedAt != nil {
		p.Published = e.PublishedAt
	}
	origin, basis := p.AgeOrigin()
	if origin != nil && e.ReadAt.Before(*origin) {
		return fmt.Errorf("read time %s is before the %s publish time %s; check --at, or give --published-at if it went out early",
			clock(&e.ReadAt), basis, clock(origin))
	}
	return nil
}

func warnAlreadyServed(out *printer, data, rel string, nums content.Numbers) error {
	db, err := store.Open(data)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query(`
		SELECT o.check_in, o.metric, o.value, o.raw_path
		FROM observations o
		JOIN numbers n ON n.post_id = o.post_id AND n.metric = o.metric AND n.raw_path = ?
		JOIN check_ins c ON c.name = o.check_in
		WHERE o.status = 'read' AND o.raw_path <> ? AND n.as_of >= o.due_at
		  AND n.as_of <= strftime('%Y-%m-%dT%H:%M:%SZ', o.due_at, (c.limit_hours - c.age_hours) || ' hours')`, rel, rel)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var checkIn, metric, path string
		var value float64
		if err := rows.Scan(&checkIn, &metric, &value, &path); err != nil {
			return err
		}
		if _, ok := nums.Get(content.Metric(metric)); ok {
			out.printf("note: %s %s stays %s from the earlier %s; if that was a typo, enter the number again with --replaces %s\n",
				checkIn, metric, strconv.FormatFloat(value, 'f', -1, 64), path, path)
		}
	}
	return rows.Err()
}

func warnJustBeforeDue(out *printer, p content.Post, e raw.Entry) {
	if e.PublishedAt != nil {
		p.Published = e.PublishedAt
	}
	origin, _ := p.AgeOrigin()
	if origin == nil {
		return
	}
	asOf := e.ReadAt
	if e.DailyThrough != nil {
		asOf = content.EndOfDay(*e.DailyThrough)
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

func summary(out *printer, verb string, sum store.Summary) {
	out.printf("%s the store: %d posts, %d numbers, %d observations read\n", verb, sum.Posts, sum.Numbers, sum.Observed)
}

func loadRecord(data string) (raw.Set, error) {
	db, err := store.OpenRecord(data)
	if err != nil {
		return raw.Set{}, err
	}
	defer func() { _ = db.Close() }()
	return store.LoadSet(db)
}

func record(out *printer, data string, push bool, message string, at time.Time, archived ...string) error {
	db, err := store.OpenRecord(data)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	parts, err := raw.ArchivedParts(data, archived...)
	if err == nil {
		var sum store.Summary
		if sum, err = store.Write(db, store.Change{Parts: parts}, at); err == nil {
			summary(out, "recomputed", sum)
		}
	}
	if err != nil {
		for _, rel := range archived {
			_ = os.Remove(filepath.Join(data, filepath.FromSlash(rel)))
		}
		return fmt.Errorf("nothing was recorded: %w", err)
	}
	return dumpAndSave(out, db, data, push, false, message, archived...)
}

func dumpAndSave(out *printer, db *sql.DB, data string, push, shrink bool, message string, paths ...string) error {
	dump, err := store.WriteDump(db, data, shrink)
	if err != nil {
		return err
	}
	return save(out, data, push, message, append(paths, dump)...)
}

func recompute(out *printer, data string, push bool, at time.Time) error {
	db, err := store.OpenRecord(data)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	sum, err := store.Recompute(db)
	if err != nil {
		return err
	}
	summary(out, "recomputed", sum)
	return dumpAndSave(out, db, data, push, false, "recompute "+at.In(content.Pacific).Format("2006-01-02 15:04"))
}

func restore(out *printer, data string, force bool) error {
	if !force {
		if differs, err := storeDiffersFromDump(data); err != nil || differs {
			if err == nil {
				err = fmt.Errorf("%s holds rows %s lacks; restoring would drop them. Commit them first (any ca write dumps the store), or pass --force", store.File, store.DumpFile)
			}
			return err
		}
	}
	sum, err := store.Restore(data)
	if err != nil {
		return err
	}
	summary(out, "restored "+store.File+" from "+store.DumpFile+" and recomputed", sum)
	return nil
}

func storeDiffersFromDump(data string) (bool, error) {
	if _, err := os.Stat(filepath.Join(data, store.File)); errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	db, err := store.OpenRecord(data)
	if errors.Is(err, store.ErrFileBuilt) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer func() { _ = db.Close() }()
	now, err := store.Dump(db)
	if err != nil {
		return false, err
	}
	saved, err := os.ReadFile(filepath.Join(data, store.DumpFile))
	if err != nil {
		return false, err
	}
	return !bytes.Equal(now, saved), nil
}

func rebuildFromArchive(out *printer, data string, force, push bool, at time.Time) error {
	if held, err := store.HoldsRecord(data); err != nil || (held && !force) {
		if err == nil {
			err = fmt.Errorf("%s already holds the record; ca restore makes it again from %s. ca rebuild --force imports %s/raw/ into a new store and drops what only the store holds (run records, Calls, reads added by SQL)", store.File, store.DumpFile, data)
		}
		return err
	}
	sum, err := store.Rebuild(data)
	if err != nil {
		return err
	}
	summary(out, "imported "+data+"/raw/ into", sum)
	db, err := store.OpenRecord(data)
	if err != nil {
		return err
	}
	defer func() { _ = db.Close() }()
	return dumpAndSave(out, db, data, push, force, "import data/raw/ into the store, "+runsDay(at))
}

func runsDay(t time.Time) string { return t.In(content.Pacific).Format(time.DateOnly) }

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
	labels, err := store.Labels(db, filter)
	if err != nil {
		return err
	}
	if len(posts) == 0 && len(labels) == 0 {
		return fmt.Errorf("no posts match %q", filter)
	}
	for _, l := range labels {
		if err := showLabels(out, l); err != nil {
			return err
		}
	}
	if len(posts) == 0 {
		return nil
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
			table.printf("%s\n", summaryLine(p.ID, c, detail[i], now))
		}
	}
	if err := flush(tw, table); err != nil {
		return err
	}
	if len(posts) > len(content.Platforms) {
		out.printf("%s", baselineNote)
		for _, p := range posts {
			out.printf("\n%s multiples\n", p.ID)
			if err := multiplesTable(out, db, p); err != nil {
				return err
			}
		}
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
		if read > 0 {
			out.printf("%s", baselineNote)
			if err := multiplesTable(out, db, p); err != nil {
				return err
			}
		}
	}
	return nil
}

const baselineNote = "\n  Multiples: each number against its Baseline, the median of up to 30 Posts of the same TYPE published before it on the same Platform at the same Check-in, leaving out its Batch; type unknown takes Posts of every type\n"

func multiplesTable(out *printer, db *sql.DB, post store.PostRow) error {
	platform := content.Platform(post.Platform)
	rows, err := store.Multiples(db, post.ID)
	if err != nil {
		return err
	}
	tw := tabwriter.NewWriter(out.w, 0, 0, 2, ' ', 0)
	table := &printer{w: tw}
	if len(rows) == 0 {
		table.printf("  (nothing read yet)\n")
	} else {
		table.printf("  CHECK-IN\tMETRIC\tVALUE\tBASELINE\tTYPE\tMULTIPLE\n")
	}
	for _, r := range rows {
		unit := ""
		if r.PerView {
			unit = "%"
		}
		baseline := "—"
		if r.Baseline != nil {
			noun := "posts"
			if r.BaselinePosts == 1 {
				noun = "post"
			}
			baseline = fmt.Sprintf("%s%s (%d %s)", decimal(*r.Baseline), unit, r.BaselinePosts, noun)
		}
		multiple := "no baseline yet"
		if r.Multiple != nil {
			multiple = times(*r.Multiple)
		}
		typ := "—"
		if platform.Typed() {
			typ = content.BaselineOf(content.PostType(r.BaselineType))
		}
		table.printf("  %s\t%s\t%s%s\t%s\t%s\t%s\n", r.CheckIn, r.Metric, decimal(r.Value), unit, baseline, typ, multiple)
	}
	return flush(tw, table)
}

func decimal(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

func times(m float64) string {
	digits := 1
	switch {
	case m >= 10:
		digits = 0
	case m > 0 && m < 0.1:
		digits = 2
	}
	return strconv.FormatFloat(m, 'f', digits, 64) + "×"
}

func flush(tw *tabwriter.Writer, p *printer) error {
	if p.err != nil {
		return p.err
	}
	return tw.Flush()
}

func summaryLine(post string, c content.CheckIn, obs []store.ObservationRow, now time.Time) string {
	views, viewsAge := "—", "—"
	for _, o := range obs {
		if o.CheckIn == c.Name && o.Status == string(content.Read) && o.Metric == "views" {
			views, viewsAge = number(o.Value), hours(o.Age)
		}
	}
	status, read, exists, due := store.CheckInStatus(c, obs, now)
	return fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%d/%d", post, c.Name, clock(due), status, views, viewsAge, read, exists)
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

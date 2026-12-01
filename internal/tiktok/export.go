package tiktok

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

// ExportEveryDays is how many days Export waits between Studio ZIPs.
const ExportEveryDays = 7

// Export downloads Studio's Download Data ZIP (Overview, Followers, Viewers
// and LIVE) when no ZIP under dataDir/raw/tiktokexport/ is from the last 7
// days. A ZIP Darrell downloads by hand and drops into
// raw/tiktokexport/<YYYY-MM-DD>/ counts the same.
type Export struct {
	studio
	dataDir string
}

func NewExport(b Browser, base, dataDir string) *Export {
	return &Export{studio: studio{b: b, base: base}, dataDir: dataDir}
}

func (e *Export) Source() string { return ExportSource }

func (e *Export) Platforms() []content.Platform { return nil }

func (e *Export) Read(time.Time, []pass.Due) (pass.Response, error) { return pass.Response{}, nil }

func (e *Export) List(now time.Time) (pass.Response, error) {
	last, err := LastExport(e.dataDir)
	if err != nil {
		return pass.Response{}, err
	}
	today := day(now)
	if !last.IsZero() && today.Before(last.AddDate(0, 0, ExportEveryDays)) {
		return pass.Response{}, nil
	}
	if err := e.session(now); err != nil {
		return pass.Response{}, err
	}
	byHand := fmt.Sprintf("drop a ZIP downloaded by hand into data/raw/%s/%s/", ExportSource, today.Format(time.DateOnly))
	p, err := e.b.Download(e.base + ExportPage)
	if err != nil {
		return pass.Response{}, pass.Skip(fmt.Sprintf("the Studio ZIP download broke (%v); %s", err, byHand))
	}
	body, err := landed(p, ExportPage)
	if err == nil {
		if _, zerr := zip.NewReader(bytes.NewReader(body), int64(len(body))); zerr != nil {
			err = fmt.Errorf("the download is not a ZIP: %w", zerr)
			if json.Valid(body) {
				err = errors.Join(err, answered(ExportPage, body))
			}
		}
	}
	var skip *pass.SkipError
	switch {
	case errors.As(err, &skip):
		return pass.Response{}, skip
	case err != nil:
		return pass.Response{}, pass.Skip(fmt.Sprintf("the Studio ZIP download broke (%v); %s", err, byHand))
	}
	return pass.Response{Name: "studio.zip", Body: body}, nil
}

// LastExport is the Pacific day of the newest ZIP under
// dataDir/raw/tiktokexport/, or the zero time when there is none.
func LastExport(dataDir string) (time.Time, error) {
	dirs, err := os.ReadDir(filepath.Join(dataDir, "raw", ExportSource))
	if errors.Is(err, os.ErrNotExist) {
		return time.Time{}, nil
	}
	if err != nil {
		return time.Time{}, err
	}
	var last time.Time
	for _, d := range dirs {
		t, err := time.ParseInLocation(time.DateOnly, d.Name(), content.Pacific)
		if err != nil || !d.IsDir() || !t.After(last) {
			continue
		}
		zips, err := filepath.Glob(filepath.Join(dataDir, "raw", ExportSource, d.Name(), "*.zip"))
		if err != nil {
			return time.Time{}, err
		}
		if len(zips) > 0 {
			last = t
		}
	}
	return last, nil
}

func day(t time.Time) time.Time {
	y, m, d := t.In(content.Pacific).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, content.Pacific)
}

var (
	overviewColumns = map[string]string{"Video Views": "views", "Profile Views": "profile_views", "Likes": "likes", "Comments": "comments", "Shares": "shares"}
	followerColumns = map[string]string{"Followers": "followers", "Difference in followers from previous day": "net_follows"}
	viewerColumns   = map[string]string{"Total Viewers": "viewers", "New Viewers": "new_viewers", "Returning Viewers": "returning_viewers"}
	clockTime       = regexp.MustCompile(`^(\d+):(\d{2}):(\d{2})$`)
	jsDate          = regexp.MustCompile(`^\w{3} (\w{3} \d{2} \d{4} \d{2}:\d{2}:\d{2}) GMT([+-]\d{4})`)
	notLetters      = regexp.MustCompile(`[^a-z0-9]+`)
)

type dayTotal struct {
	metric string
	day    time.Time
}

// ParseExport reads a Studio ZIP archived under raw/tiktokexport/ into
// account totals: one per metric and Pacific day, from Overview,
// FollowerHistory and Viewers, and LIVE days as live_* metrics. Overview and
// Follower dates carry no year: each is the latest such day not after the
// day the ZIP was kept. A day listed twice with different numbers is left
// out, and a LIVE day of all zeros had no LIVE.
func ParseExport(b []byte, rel string) (raw.Collected, error) {
	readAt, err := keptAt(rel)
	if err != nil {
		return raw.Collected{}, err
	}
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return raw.Collected{}, err
	}
	values := map[dayTotal][]float64{}
	var order []dayTotal
	add := func(k dayTotal, v float64) {
		if _, ok := values[k]; !ok {
			order = append(order, k)
		}
		values[k] = append(values[k], v)
	}
	var total int64
	for _, f := range zr.File {
		name := strings.ToLower(path.Base(f.Name))
		if !strings.HasSuffix(name, ".csv") {
			continue
		}
		rows, size, err := readCSV(f)
		if total += size; err == nil && total > MaxZipBytes {
			err = fmt.Errorf("the ZIP's CSVs unpack to more than %d bytes; a Studio export is far smaller", MaxZipBytes)
		}
		if err != nil {
			return raw.Collected{}, fmt.Errorf("%s: %w", f.Name, err)
		}
		switch {
		case strings.Contains(name, "live"):
			err = liveRows(rows, add)
		case strings.Contains(name, "overview"):
			err = dailyRows(rows, overviewColumns, readAt, add)
		case strings.Contains(name, "follower") && strings.Contains(name, "history"):
			err = dailyRows(rows, followerColumns, readAt, add)
		case strings.Contains(name, "viewer"):
			err = dailyRows(rows, viewerColumns, readAt, add)
		}
		if err != nil {
			return raw.Collected{}, fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	var c raw.Collected
	for _, k := range order {
		vs := values[k]
		if !allEqual(vs) {
			continue
		}
		c.Totals = append(c.Totals, raw.AccountTotal{Platform: content.TikTok, Metric: k.metric, Value: vs[0], From: k.day, Through: k.day, ReadAt: readAt, Source: content.StudioExport, Path: rel})
	}
	if len(c.Totals) == 0 {
		return raw.Collected{}, errors.New("the ZIP holds no Overview, FollowerHistory, Viewers or LIVE numbers")
	}
	return c, nil
}

func keptAt(rel string) (time.Time, error) {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 2 {
		return time.Time{}, fmt.Errorf("%s: want raw/%s/<YYYY-MM-DD>/<file>", rel, ExportSource)
	}
	d, err := time.ParseInLocation(time.DateOnly, parts[len(parts)-2], content.Pacific)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s: want raw/%s/<YYYY-MM-DD>/<file>", rel, ExportSource)
	}
	clock, _, found := strings.Cut(parts[len(parts)-1], "-")
	if t, err := time.ParseInLocation("2006-01-02 150405", d.Format(time.DateOnly)+" "+clock, content.Pacific); found && err == nil {
		return t, nil
	}
	return d, nil
}

// MaxCSVBytes and MaxZipBytes cap what ParseExport unpacks from one CSV and
// from the whole Studio ZIP.
const (
	MaxCSVBytes = 8 << 20
	MaxZipBytes = 32 << 20
)

func readCSV(f *zip.File) ([][]string, int64, error) {
	if f.UncompressedSize64 > MaxCSVBytes {
		return nil, 0, fmt.Errorf("unpacks to %d bytes, over the %d-byte cap for one CSV", f.UncompressedSize64, MaxCSVBytes)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(io.LimitReader(rc, MaxCSVBytes+1))
	if err != nil {
		return nil, 0, err
	}
	if len(b) > MaxCSVBytes {
		return nil, 0, fmt.Errorf("unpacks to more than the %d-byte cap for one CSV", MaxCSVBytes)
	}
	rows, err := parseCSV(b)
	return rows, int64(len(b)), err
}

func parseCSV(b []byte) ([][]string, error) {
	r := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, []byte("\ufeff"))))
	rows, err := r.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 || len(rows[0]) == 0 || strings.TrimSpace(rows[0][0]) != "Date" {
		return nil, errors.New("want a header row starting with Date")
	}
	return rows, nil
}

func dailyRows(rows [][]string, columns map[string]string, readAt time.Time, add func(dayTotal, float64)) error {
	header := rows[0]
	for _, row := range rows[1:] {
		d, err := yearless(row[0], readAt)
		if err != nil {
			return err
		}
		for i, h := range header[1:] {
			metric, ok := columns[strings.TrimSpace(h)]
			if !ok {
				continue
			}
			v, ok, err := number(row[i+1])
			if err != nil {
				return fmt.Errorf("%s %s: %w", row[0], h, err)
			}
			if ok {
				add(dayTotal{metric, d}, v)
			}
		}
	}
	return nil
}

func yearless(label string, readAt time.Time) (time.Time, error) {
	t, err := time.Parse("January 2", strings.TrimSpace(label))
	if err != nil {
		return time.Time{}, fmt.Errorf("date %q: want a month and day such as January 12", label)
	}
	kept := day(readAt)
	for y := kept.Year(); y > kept.Year()-8; y-- {
		d := time.Date(y, t.Month(), t.Day(), 0, 0, 0, 0, content.Pacific)
		if d.Month() == t.Month() && !d.After(kept) {
			return d, nil
		}
	}
	return time.Time{}, fmt.Errorf("date %q: no such day in the 8 years before %s", label, kept.Format(time.DateOnly))
}

func liveRows(rows [][]string, add func(dayTotal, float64)) error {
	header := rows[0]
	for _, row := range rows[1:] {
		d, err := liveDay(row[0])
		if err != nil {
			return err
		}
		type cell struct {
			metric string
			v      float64
		}
		var cells []cell
		streamed := false
		for i, h := range header[1:] {
			v, ok, err := number(row[i+1])
			if err != nil {
				return fmt.Errorf("%s %s: %w", row[0], h, err)
			}
			if ok {
				cells = append(cells, cell{"live_" + strings.Trim(notLetters.ReplaceAllString(strings.ToLower(h), "_"), "_"), v})
				streamed = streamed || v != 0
			}
		}
		if !streamed {
			continue
		}
		for _, c := range cells {
			add(dayTotal{c.metric, d}, c.v)
		}
	}
	return nil
}

func liveDay(label string) (time.Time, error) {
	m := jsDate.FindStringSubmatch(strings.TrimSpace(label))
	if m == nil {
		return time.Time{}, fmt.Errorf("LIVE date %q: want a date such as Fri Nov 06 2026 16:00:00 GMT-0800", label)
	}
	t, err := time.Parse("Jan 02 2006 15:04:05 -0700", m[1]+" "+m[2])
	if err != nil {
		return time.Time{}, fmt.Errorf("LIVE date %q: %w", label, err)
	}
	y, mo, d := t.UTC().Date()
	return time.Date(y, mo, d, 0, 0, 0, 0, content.Pacific), nil
}

func number(s string) (float64, bool, error) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" || s == "-" {
		return 0, false, nil
	}
	if m := clockTime.FindStringSubmatch(s); m != nil {
		h, _ := strconv.Atoi(m[1])
		mi, _ := strconv.Atoi(m[2])
		se, _ := strconv.Atoi(m[3])
		return float64(h*3600 + mi*60 + se), true, nil
	}
	v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	if err != nil {
		return 0, false, fmt.Errorf("%q is not a number", s)
	}
	return v, true, nil
}

func allEqual(vs []float64) bool {
	for _, v := range vs[1:] {
		if v != vs[0] {
			return false
		}
	}
	return true
}

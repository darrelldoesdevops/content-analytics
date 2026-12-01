package raw

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

// Sheet columns that describe a row but hold no number. The sheet's snapshot
// and due_at are its own schedule (24h, 72h, 7d); Check-ins come from
// content.CheckIns, and ages are recomputed from observed_at.
var sheetIgnored = map[string]bool{
	"snapshot":                      true,
	"due_at":                        true,
	"actual_age_hours":              true,
	"evidence_path":                 true,
	"exceptions":                    true,
	"traffic_source_breakdown_path": true,
	"retention_curve_path":          true,
	"published_cover_path":          true,
	"opening_frame_path":            true,
	"thumbnail_title_change_log":    true,
}

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

var sheetRequired = []string{"post", "platform", "planned_publish_at", "actual_publish_at", "url", "observed_at"}

// ParseSheet reads a batch sheet such as sc01's performance-observations.csv.
// Each row is one Post at one of the sheet's snapshots; its "post" column is
// the Piece name (D1, D2, ...). A blank cell was not read. Numbers in the
// sheet were typed by hand, so their source is manual.
func ParseSheet(b []byte, batch, path string) (Set, error) {
	if err := checkName("batch", batch); err != nil {
		return Set{}, fmt.Errorf("%s: %w", path, err)
	}
	rows, err := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(b, utf8BOM))).ReadAll()
	if err != nil {
		return Set{}, fmt.Errorf("%s: %w", path, err)
	}
	if len(rows) == 0 {
		return Set{}, fmt.Errorf("%s: empty sheet", path)
	}
	col := map[string]int{}
	metricCols := map[int]content.Metric{}
	for i, name := range rows[0] {
		name = strings.TrimSpace(name)
		col[name] = i
		if sheetIgnored[name] || slices.Contains(sheetRequired, name) {
			continue
		}
		m, err := content.ParseMetric(name)
		if err != nil {
			return Set{}, fmt.Errorf("%s: column %q is neither a metric nor a known sheet column", path, name)
		}
		metricCols[i] = m
	}
	for _, name := range sheetRequired {
		if _, ok := col[name]; !ok {
			return Set{}, fmt.Errorf("%s: missing column %q", path, name)
		}
	}

	var set Set
	for n, row := range rows[1:] {
		line := n + 2
		cell := func(name string) string { return strings.TrimSpace(row[col[name]]) }
		where := fmt.Sprintf("%s line %d", path, line)

		name := cell("post")
		if err := checkName("piece", name); err != nil {
			return Set{}, fmt.Errorf("%s: %w", where, err)
		}
		platform, err := content.ParsePlatform(cell("platform"))
		if err != nil {
			return Set{}, fmt.Errorf("%s: %w", where, err)
		}
		piece := content.NewPieceID(batch, name)
		post := content.Post{ID: piece.Post(platform), Piece: piece, Batch: batch, PieceName: name, Platform: platform, URL: cell("url")}
		if post.Planned, err = optionalTime(cell("planned_publish_at")); err != nil {
			return Set{}, fmt.Errorf("%s: planned_publish_at: %w", where, err)
		}
		if post.Published, err = optionalTime(cell("actual_publish_at")); err != nil {
			return Set{}, fmt.Errorf("%s: actual_publish_at: %w", where, err)
		}
		set.Posts = append(set.Posts, post)

		var nums content.Numbers
		for i, m := range metricCols {
			v, ok, err := ParseNumber(row[i])
			if err != nil {
				return Set{}, fmt.Errorf("%s: %s: %w", where, m, err)
			}
			if ok {
				nums.Set(m, v)
			}
		}
		if nums.Len() == 0 {
			continue
		}
		observed, err := optionalTime(cell("observed_at"))
		if err != nil {
			return Set{}, fmt.Errorf("%s: observed_at: %w", where, err)
		}
		if observed == nil {
			return Set{}, fmt.Errorf("%s: has numbers but no observed_at, so their age is unknown", where)
		}
		set.Reads = append(set.Reads, Read{
			Path: path, Post: post.ID, ReadAt: *observed, AsOf: *observed,
			Kind: content.Poll, Source: content.Manual, Numbers: nums,
		})
	}
	return set, nil
}

func optionalTime(s string) (*time.Time, error) {
	if s == "" {
		return nil, nil
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// ParseNumber reads a number as typed by hand: "1,234" and "12.5%" are
// accepted. ok is false for a blank: a number not read is absent.
func ParseNumber(s string) (v float64, ok bool, err error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false, nil
	}
	clean := strings.TrimSuffix(strings.ReplaceAll(s, ",", ""), "%")
	v, err = strconv.ParseFloat(clean, 64)
	if err != nil || math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0, false, fmt.Errorf("%q is not a number (leave it out if it was not read)", s)
	}
	return v, true, nil
}

// ImportSheet copies a batch sheet byte for byte into
// dataDir/raw/sheet/<today>/<batch>-<HHMMSS>.csv, after checking it parses.
// Importing the same bytes as the latest copy is a no-op that returns it.
func ImportSheet(dataDir, src, batch string, now time.Time) (rel string, copied bool, err error) {
	b, err := os.ReadFile(src)
	if err != nil {
		return "", false, err
	}
	if _, err := ParseSheet(b, batch, src); err != nil {
		return "", false, err
	}
	copies, err := filepath.Glob(filepath.Join(dataDir, "raw", "sheet", "*", batch+"-*.csv"))
	if err != nil {
		return "", false, err
	}
	if len(copies) > 0 {
		latest := copies[len(copies)-1]
		if old, err := os.ReadFile(latest); err == nil && bytes.Equal(old, b) {
			rel, err := filepath.Rel(dataDir, latest)
			return filepath.ToSlash(rel), false, err
		}
	}
	local := now.In(content.Pacific)
	rel = filepath.ToSlash(filepath.Join("raw", "sheet", local.Format(time.DateOnly), batch+"-"+local.Format("150405")+".csv"))
	if err := writeNew(filepath.Join(dataDir, rel), b); err != nil {
		return "", false, err
	}
	return rel, true, nil
}

func writeNew(path string, b []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s already exists and Raw reads are never edited", path)
	}
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

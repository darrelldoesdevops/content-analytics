package youtube

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

type curve struct {
	Video       string          `json:"video"`
	CheckIn     string          `json:"check_in"`
	PublishedAt string          `json:"published_at"`
	Report      json.RawMessage `json:"report"`
}

// CurvedIn is a Curved that reads the store in dataDir.
func CurvedIn(dataDir string) func() (map[string]bool, error) {
	return func() (map[string]bool, error) {
		db, err := store.Open(dataDir)
		if err != nil {
			return nil, err
		}
		defer func() { _ = db.Close() }()
		return store.RetentionRead(db)
	}
}

func (c *Collector) curves(now time.Time, r *response, videos []upload) error {
	arrived, err := lastDay(r.Account)
	if err != nil || arrived == "" {
		return err
	}
	curved := map[string]bool{}
	if c.Curved != nil {
		read, err := c.Curved()
		if err != nil {
			return fmt.Errorf("reading which videos have a retention curve: %w", err)
		}
		maps.Copy(curved, read)
	}
	for _, v := range videos {
		for _, ci := range content.CheckIns {
			through, key := throughDay(ci.SpanFrom(v.published).Due), WatchURL(v.id)+" "+ci.Name
			if ci.ViewsOnly || !inWindow(through, now) || date(through) > arrived || curved[key] {
				continue
			}
			curved[key] = true
			q := url.Values{
				"startDate": {date(dayOf(v.published))}, "endDate": {date(through)},
				"dimensions": {"elapsedVideoTimeRatio"}, "metrics": {"audienceWatchRatio,relativeRetentionPerformance"}, "filters": {"video==" + v.id},
			}
			body, ok, err := c.tryReport(now, r, q)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
			cv := curve{Video: v.id, CheckIn: ci.Name, PublishedAt: v.published.Format(time.RFC3339), Report: body}
			points, err := retentionPoints(cv, now, "", arrived)
			if err == nil {
				err = raw.CheckRetention(points)
			}
			if err != nil {
				c.fail(r, reportName(q), fmt.Sprintf("retention of %s at %s: %v", v.id, ci.Name, err))
				continue
			}
			r.Curves = append(r.Curves, cv)
		}
	}
	return nil
}

func retentionPoints(cv curve, at time.Time, path, arrived string) ([]raw.RetentionPoint, error) {
	published, err := time.Parse(time.RFC3339, cv.PublishedAt)
	if err != nil {
		return nil, fmt.Errorf("published_at: %w", err)
	}
	i := slices.IndexFunc(content.CheckIns, func(c content.CheckIn) bool { return c.Name == cv.CheckIn })
	if i < 0 {
		return nil, fmt.Errorf("check_in %q is not a Check-in", cv.CheckIn)
	}
	through := throughDay(content.CheckIns[i].SpanFrom(published).Due)
	asOf := content.EndOfDay(through)
	if asOf.After(at) || arrived == "" || date(through) > arrived {
		return nil, nil
	}
	rep, err := reportIn(cv.Report)
	if err != nil {
		return nil, err
	}
	ec, wc, rc := rep.column("elapsedVideoTimeRatio"), rep.column("audienceWatchRatio"), rep.column("relativeRetentionPerformance")
	if ec < 0 || wc < 0 {
		return nil, fmt.Errorf("a retention report without elapsedVideoTimeRatio and audienceWatchRatio columns")
	}
	var out []raw.RetentionPoint
	for _, row := range rep.Rows {
		p := raw.RetentionPoint{URL: WatchURL(cv.Video), CheckIn: cv.CheckIn, AsOf: asOf, ReadAt: at, Path: path}
		if p.Elapsed, err = rep.number(row, ec); err != nil {
			return nil, err
		}
		if row[wc] == nil {
			return nil, fmt.Errorf("audienceWatchRatio is null at elapsedVideoTimeRatio %v", p.Elapsed)
		}
		if p.Watch, err = rep.number(row, wc); err != nil {
			return nil, err
		}
		if rc >= 0 && row[rc] != nil {
			v, err := rep.number(row, rc)
			if err != nil {
				return nil, err
			}
			p.Relative = &v
		}
		out = append(out, p)
	}
	return out, nil
}

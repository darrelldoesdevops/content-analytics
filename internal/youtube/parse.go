package youtube

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

type response struct {
	At       string            `json:"at"`
	Channel  json.RawMessage   `json:"channel,omitempty"`
	Uploads  []json.RawMessage `json:"uploads,omitempty"`
	Types    []typeReport      `json:"types,omitempty"`
	Account  json.RawMessage   `json:"account,omitempty"`
	History  []history         `json:"history,omitempty"`
	Live     []history         `json:"live,omitempty"`
	Polls    []json.RawMessage `json:"polls,omitempty"`
	Reach    *reach            `json:"reach,omitempty"`
	Curves   []curve           `json:"retention,omitempty"`
	Failures []failure         `json:"failures,omitempty"`
}

type typeReport struct {
	Video  string          `json:"video"`
	Report json.RawMessage `json:"report"`
}

type failure struct {
	Report string `json:"report"`
	Error  string `json:"error"`
}

type history struct {
	Video       string          `json:"video"`
	PublishedAt string          `json:"published_at"`
	Report      json.RawMessage `json:"report"`
}

type upload struct {
	id        string
	published time.Time
}

type report struct {
	ColumnHeaders []struct {
		Name string `json:"name"`
	} `json:"columnHeaders"`
	Rows [][]any `json:"rows"`
}

func reportIn(b []byte) (report, error) {
	var r report
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&r); err != nil {
		return report{}, fmt.Errorf("analytics report: %w", err)
	}
	for i, row := range r.Rows {
		if len(row) != len(r.ColumnHeaders) {
			return report{}, fmt.Errorf("analytics report row %d has %d cells for %d columns", i+1, len(row), len(r.ColumnHeaders))
		}
	}
	return r, nil
}

func (r report) column(name string) int {
	for i, h := range r.ColumnHeaders {
		if h.Name == name {
			return i
		}
	}
	return -1
}

func (r report) text(row []any, col int) string {
	s, _ := row[col].(string)
	return s
}

func (r report) number(row []any, col int) (float64, error) {
	n, ok := row[col].(json.Number)
	if !ok {
		return 0, fmt.Errorf("%s is %v, not a number", r.ColumnHeaders[col].Name, row[col])
	}
	return n.Float64()
}

func uploadsIn(b []byte) ([]upload, string, error) {
	var l struct {
		NextPageToken string `json:"nextPageToken"`
		Items         []struct {
			ContentDetails struct {
				VideoID          string `json:"videoId"`
				VideoPublishedAt string `json:"videoPublishedAt"`
			} `json:"contentDetails"`
			Status *struct {
				PrivacyStatus string `json:"privacyStatus"`
			} `json:"status"`
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, "", fmt.Errorf("playlistItems: %w", err)
	}
	var out []upload
	for _, it := range l.Items {
		d := it.ContentDetails
		if d.VideoID == "" || d.VideoPublishedAt == "" || (it.Status != nil && it.Status.PrivacyStatus != "public") {
			continue
		}
		t, err := time.Parse(time.RFC3339, d.VideoPublishedAt)
		if err != nil {
			return nil, "", fmt.Errorf("playlistItems %s videoPublishedAt: %w", d.VideoID, err)
		}
		out = append(out, upload{id: d.VideoID, published: t})
	}
	return out, l.NextPageToken, nil
}

var postTypes = map[string]content.PostType{
	"shorts":        content.Short,
	"videoondemand": content.LongForm,
	"livestream":    content.Live,
}

func postType(s string) content.PostType {
	return postTypes[strings.ToLower(strings.ReplaceAll(s, "_", ""))]
}

// Parse reads one archived List or Read response into Listed Posts, Raw
// reads and account totals.
func Parse(b []byte, path string) (raw.Collected, error) {
	var r response
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return raw.Collected{}, err
	}
	at, err := time.Parse(time.RFC3339, r.At)
	if err != nil {
		return raw.Collected{}, fmt.Errorf("at: %w", err)
	}
	var c raw.Collected

	types := map[string]content.PostType{}
	for _, t := range r.Types {
		if types[t.Video], err = typeIn(t.Report); err != nil {
			return raw.Collected{}, fmt.Errorf("the type report of %s: %w", t.Video, err)
		}
	}

	listed := map[string]bool{}
	for _, body := range r.Uploads {
		page, _, err := uploadsIn(body)
		if err != nil {
			return raw.Collected{}, err
		}
		for _, u := range page {
			if listed[u.id] || u.published.After(at) {
				continue
			}
			listed[u.id] = true
			published := u.published
			c.Listed = append(c.Listed, raw.Listed{Platform: content.YouTube, Type: types[u.id], Key: u.id, URL: WatchURL(u.id), PublishedAt: &published})
		}
	}

	arrived, err := lastDay(r.Account)
	if err != nil {
		return raw.Collected{}, err
	}
	for _, h := range r.History {
		reads, err := dailyReads(h, at, path, arrived)
		if err != nil {
			return raw.Collected{}, fmt.Errorf("history of %s: %w", h.Video, err)
		}
		c.Reads = append(c.Reads, reads...)
	}
	for _, l := range r.Live {
		if c.Reads, err = addConcurrents(c.Reads, l, at, path, arrived); err != nil {
			return raw.Collected{}, fmt.Errorf("the concurrent viewers of %s: %w", l.Video, err)
		}
	}
	for _, cv := range r.Curves {
		points, err := retentionPoints(cv, at, path, arrived)
		if err != nil {
			return raw.Collected{}, fmt.Errorf("retention of %s at %s: %w", cv.Video, cv.CheckIn, err)
		}
		c.Curves = append(c.Curves, points...)
	}

	for _, body := range r.Polls {
		reads, err := polls(body, at, path)
		if err != nil {
			return raw.Collected{}, err
		}
		c.Reads = append(c.Reads, reads...)
	}

	if len(r.Account) > 0 {
		if c.Totals, err = accountTotals(r.Account, at, path); err != nil {
			return raw.Collected{}, err
		}
	}
	if r.Reach != nil {
		for _, f := range r.Reach.Files {
			if reach, err := reachIn(f, at); err == nil {
				c.Reach = append(c.Reach, reach)
			}
		}
	}
	return c, nil
}

var summed = map[string]content.Metric{
	"views":             "views",
	"engagedViews":      "engaged_views",
	"shares":            "shares",
	"subscribersGained": "follows_attributed",
}

var averaged = map[string]content.Metric{
	"averageViewDuration":   "average_watch_seconds",
	"averageViewPercentage": "average_percentage_viewed",
}

func typeIn(b json.RawMessage) (content.PostType, error) {
	rep, err := reportIn(b)
	if err != nil {
		return "", err
	}
	ti, vi := rep.column("creatorContentType"), rep.column("views")
	if ti < 0 || vi < 0 {
		return "", fmt.Errorf("no creatorContentType or views column")
	}
	most, typ := -1.0, content.PostType("")
	for _, row := range rep.Rows {
		views, err := rep.number(row, vi)
		if err != nil {
			return "", err
		}
		if views > most {
			most, typ = views, postType(rep.text(row, ti))
		}
	}
	return typ, nil
}

var concurrentMetrics = map[string]content.Metric{
	"peakConcurrentViewers":    "peak_concurrent_viewers",
	"averageConcurrentViewers": "average_concurrent_viewers",
}

func concurrents(b json.RawMessage) (content.Numbers, []string, error) {
	var n content.Numbers
	rep, err := reportIn(b)
	if err != nil {
		return n, nil, err
	}
	if len(rep.Rows) == 0 {
		return n, []string{"Google sent no minutes"}, nil
	}
	var missing []string
	for _, name := range slices.Sorted(maps.Keys(concurrentMetrics)) {
		col := rep.column(name)
		if col < 0 {
			missing = append(missing, name+" is not in the report")
			continue
		}
		var sum, peak float64
		read := true
		for _, row := range rep.Rows {
			v, err := rep.number(row, col)
			if err != nil {
				read = false
				break
			}
			sum, peak = sum+v, max(peak, v)
		}
		switch {
		case !read:
			missing = append(missing, name+" is not a number in every minute")
		case name == "peakConcurrentViewers":
			n.Set(concurrentMetrics[name], peak)
		default:
			n.Set(concurrentMetrics[name], math.Round(sum/float64(len(rep.Rows))*100)/100)
		}
	}
	return n, missing, nil
}

func dailyReads(h history, at time.Time, path, arrived string) ([]raw.Read, error) {
	published, err := time.Parse(time.RFC3339, h.PublishedAt)
	if err != nil {
		return nil, fmt.Errorf("published_at: %w", err)
	}
	rep, err := reportIn(h.Report)
	if err != nil {
		return nil, err
	}
	dayCol, viewsCol := rep.column("day"), rep.column("views")
	if dayCol < 0 || viewsCol < 0 {
		return nil, fmt.Errorf("a daily report without day and views columns")
	}
	rows := map[string][]any{}
	for _, row := range rep.Rows {
		rows[rep.text(row, dayCol)] = row
	}

	var out []raw.Read
	for _, c := range content.CheckIns {
		through := throughDay(c.SpanFrom(published).Due)
		asOf := content.EndOfDay(through)
		if !inWindow(through, at) || asOf.After(at) {
			continue
		}
		var days [][]any
		complete := true
		for d := dayOf(published); !d.After(through); d = d.AddDate(0, 0, 1) {
			if row, ok := rows[date(d)]; ok {
				days = append(days, row)
			} else if arrived == "" || date(d) > arrived {
				complete = false
				break
			}
		}
		if !complete {
			continue
		}
		var n content.Numbers
		for name, metric := range summed {
			col := rep.column(name)
			if col < 0 || (c.ViewsOnly && metric != "views") {
				continue
			}
			var sum float64
			for _, row := range days {
				v, err := rep.number(row, col)
				if err != nil {
					return nil, err
				}
				sum += v
			}
			n.Set(metric, sum)
		}
		for name, metric := range averaged {
			col := rep.column(name)
			if col < 0 || c.ViewsOnly {
				continue
			}
			var views, weighted float64
			for _, row := range days {
				v, err := rep.number(row, viewsCol)
				if err != nil {
					return nil, err
				}
				a, err := rep.number(row, col)
				if err != nil {
					return nil, err
				}
				views += v
				weighted += v * a
			}
			if views > 0 {
				n.Set(metric, math.Round(weighted/views*100)/100)
			}
		}
		out = append(out, raw.Read{Path: path, URL: WatchURL(h.Video), ReadAt: at, AsOf: asOf, Kind: content.Daily, Source: content.API, Numbers: n})
	}
	return out, nil
}

func addConcurrents(reads []raw.Read, l history, at time.Time, path, arrived string) ([]raw.Read, error) {
	published, err := time.Parse(time.RFC3339, l.PublishedAt)
	if err != nil {
		return nil, fmt.Errorf("published_at: %w", err)
	}
	live, _, err := concurrents(l.Report)
	if err != nil || live.Len() == 0 {
		return reads, err
	}
	link := WatchURL(l.Video)
	for _, c := range content.CheckIns {
		through := throughDay(c.SpanFrom(published).Due)
		asOf := content.EndOfDay(through)
		if c.ViewsOnly || !inWindow(through, at) {
			continue
		}
		i := slices.IndexFunc(reads, func(r raw.Read) bool { return r.URL == link && r.AsOf.Equal(asOf) })
		if i < 0 {
			if arrived == "" || date(through) > arrived {
				continue
			}
			reads = append(reads, raw.Read{Path: path, URL: link, ReadAt: at, AsOf: asOf, Kind: content.Daily, Source: content.API})
			i = len(reads) - 1
		}
		for metric, v := range live.All() {
			reads[i].Numbers.Set(metric, v)
		}
	}
	return reads, nil
}

func lastDay(account json.RawMessage) (string, error) {
	if len(account) == 0 {
		return "", nil
	}
	rep, err := reportIn(account)
	if err != nil {
		return "", err
	}
	col, last := rep.column("day"), ""
	if col < 0 {
		return "", fmt.Errorf("an account report without a day column")
	}
	for _, row := range rep.Rows {
		last = max(last, rep.text(row, col))
	}
	return last, nil
}

func polls(b []byte, at time.Time, path string) ([]raw.Read, error) {
	var l struct {
		Items []struct {
			ID         string `json:"id"`
			Statistics struct {
				ViewCount    *string `json:"viewCount"`
				LikeCount    *string `json:"likeCount"`
				CommentCount *string `json:"commentCount"`
			} `json:"statistics"`
		} `json:"items"`
	}
	if err := json.Unmarshal(b, &l); err != nil {
		return nil, fmt.Errorf("videos: %w", err)
	}
	var out []raw.Read
	for _, it := range l.Items {
		var n content.Numbers
		for metric, s := range map[content.Metric]*string{"views": it.Statistics.ViewCount, "likes": it.Statistics.LikeCount, "comments": it.Statistics.CommentCount} {
			if s == nil {
				continue
			}
			v, err := strconv.ParseFloat(*s, 64)
			if err != nil || v < 0 {
				return nil, fmt.Errorf("videos %s %s %q is not a count", it.ID, metric, *s)
			}
			n.Set(metric, v)
		}
		if n.Len() > 0 {
			out = append(out, raw.Read{Path: path, URL: WatchURL(it.ID), ReadAt: at, AsOf: at, Kind: content.Poll, Source: content.API, Numbers: n})
		}
	}
	return out, nil
}

func accountTotals(b []byte, at time.Time, path string) ([]raw.AccountTotal, error) {
	rep, err := reportIn(b)
	if err != nil {
		return nil, err
	}
	dayCol := rep.column("day")
	if dayCol < 0 {
		return nil, fmt.Errorf("an account report without a day column")
	}
	var out []raw.AccountTotal
	for _, row := range rep.Rows {
		day, err := time.ParseInLocation(time.DateOnly, rep.text(row, dayCol), content.Pacific)
		if err != nil {
			return nil, fmt.Errorf("account report day: %w", err)
		}
		value := func(name string) (*float64, error) {
			col := rep.column(name)
			if col < 0 {
				return nil, nil
			}
			v, err := rep.number(row, col)
			return &v, err
		}
		var views, minutes, gained, lost *float64
		for name, dst := range map[string]**float64{"views": &views, "estimatedMinutesWatched": &minutes, "subscribersGained": &gained, "subscribersLost": &lost} {
			if *dst, err = value(name); err != nil {
				return nil, err
			}
		}
		add := func(metric string, v float64) {
			out = append(out, raw.AccountTotal{Platform: content.YouTube, Metric: metric, Value: v, From: day, Through: day, ReadAt: at, Source: content.API, Path: path})
		}
		if views != nil {
			add("views", *views)
		}
		if minutes != nil {
			add("watch_minutes", *minutes)
		}
		if gained != nil && lost != nil {
			add("net_follows", *gained-*lost)
		}
	}
	return out, nil
}

// Package checkout is the Daily pass's collector for checkout page visits. It
// asks Vercel Web Analytics for the visitors and page views of the checkout
// page, requestPath /, over windows given in epoch milliseconds
// (https://vercel.com/docs/analytics/web-analytics-api):
//
//   - each whole Pacific day since 2026-11-23 that has no read yet, from
//     visits/aggregate
//     (https://vercel.com/docs/rest-api/web-analytics/aggregates-page-views)
//     while the day starts within Reach days, inside Hobby's one-month
//     reporting window (https://vercel.com/docs/analytics/limits-and-pricing);
//   - an older day from visits/count
//     (https://vercel.com/docs/rest-api/web-analytics/counts-page-views),
//     which is not bounded by that window; if Vercel refuses it, the refusal is
//     kept as the reason the day stays missing;
//   - the range from 2026-11-23 to now, from visits/count.
//
// The checkout has no Posts, so List takes the reads and Read is never asked.
// Every Vercel response of a pass is archived in one file, each kept exactly as
// it arrived beside the window and endpoint it answers.
package checkout

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

const Source = "checkout"

// Reach is how many days back a day may start and still be read from
// visits/aggregate: inside Hobby's one-month reporting window with a margin.
const Reach = 29

// API is Vercel's REST API.
const API = "https://api.vercel.com"

const (
	queryPath  = "/v1/query/web-analytics/visits/"
	pageFilter = "requestPath eq '/'"
	maxBody    = 1 << 20
)

func init() { raw.RegisterParser(Source, Parse) }

type Collector struct {
	API         string
	Credentials func() (Credentials, error)
	Known       func() (map[string]bool, error)
	Client      *http.Client
}

// New is the collector ca pass runs: credentials from envFile, the days
// already read from the store in dataDir.
func New(envFile, dataDir string) *Collector {
	return &Collector{
		API:         API,
		Credentials: func() (Credentials, error) { return LoadEnv(envFile) },
		Known:       func() (map[string]bool, error) { return KnownIn(dataDir) },
		Client:      &http.Client{Timeout: 30 * time.Second},
	}
}

// KnownIn is the days the store in dataDir already has a checkout read or a
// refusal of.
func KnownIn(dataDir string) (map[string]bool, error) {
	db, err := store.Open(dataDir)
	if err != nil {
		return nil, err
	}
	defer func() { _ = db.Close() }()
	return store.CheckoutDays(db)
}

func (c *Collector) Source() string { return Source }

func (c *Collector) Platforms() []content.Platform { return nil }

func (c *Collector) Read(time.Time, []pass.Due) (pass.Response, error) { return pass.Response{}, nil }

type window struct {
	Span     raw.Span `json:"span"`
	Endpoint string   `json:"endpoint"`
	Since    string   `json:"since"`
	Until    string   `json:"until"`
	Status   int      `json:"status,omitempty"`
	Error    string   `json:"error,omitempty"`
	since    time.Time
	until    time.Time
}

func newWindow(span raw.Span, endpoint string, since, until time.Time) window {
	return window{Span: span, Endpoint: endpoint, Since: since.Format(time.RFC3339Nano), Until: until.Format(time.RFC3339Nano), since: since, until: until}
}

func windows(now time.Time, known map[string]bool) []window {
	now = now.In(content.Pacific)
	reach := now.AddDate(0, 0, -Reach)
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, content.Pacific)
	var out []window
	for day := content.CheckoutFrom; day.Before(today); day = day.AddDate(0, 0, 1) {
		if known[day.Format(time.DateOnly)] {
			continue
		}
		endpoint := raw.Aggregate
		if day.Before(reach) {
			endpoint = raw.Count
		}
		out = append(out, newWindow(raw.DaySpan, endpoint, day, day.AddDate(0, 0, 1).Add(-time.Millisecond)))
	}
	if now.After(content.CheckoutFrom) {
		out = append(out, newWindow(raw.SinceSpan, raw.Count, content.CheckoutFrom, now))
	}
	return out
}

func (c *Collector) List(now time.Time) (pass.Response, error) {
	creds, err := c.Credentials()
	if err != nil {
		return pass.Response{}, pass.Skip(err.Error())
	}
	known, err := c.Known()
	if err != nil {
		return pass.Response{}, err
	}
	ws := windows(now, known)
	if len(ws) == 0 {
		return pass.Response{}, nil
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, "{\"at\":%q,\"queries\":[", now.In(content.Pacific).Format(time.RFC3339))
	for i, w := range ws {
		body, err := c.ask(creds, &w)
		if err != nil {
			return pass.Response{}, err
		}
		head, err := json.Marshal(w)
		if err != nil {
			return pass.Response{}, err
		}
		if i > 0 {
			b.WriteString(",\n")
		}
		if body == nil {
			b.Write(head)
			continue
		}
		b.Write(head[:len(head)-1])
		b.WriteString(`,"response":`)
		b.Write(body)
		b.WriteString("}")
	}
	b.WriteString("]}\n")
	return pass.Response{Name: "visits.json", Body: b.Bytes()}, nil
}

func (c *Collector) ask(creds Credentials, w *window) ([]byte, error) {
	q := url.Values{
		"projectId": {creds.Project},
		"teamId":    {creds.Team},
		"since":     {strconv.FormatInt(w.since.UnixMilli(), 10)},
		"until":     {strconv.FormatInt(w.until.UnixMilli(), 10)},
		"filter":    {pageFilter},
	}
	if w.Endpoint == raw.Aggregate {
		q.Set("by", "requestPath")
	}
	req, err := http.NewRequest(http.MethodGet, c.API+queryPath+w.Endpoint+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+creds.Token)
	res, err := c.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("asking Vercel for %s visits: %w", w.label(), err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil {
		return nil, fmt.Errorf("reading Vercel's answer for %s visits: %w", w.label(), err)
	}
	switch code := res.StatusCode; {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return nil, pass.Skip(fmt.Sprintf("Vercel refused the %s in %s (%d %s)", TokenName, EnvFile, code, vercelError(body)))
	case code == http.StatusTooManyRequests || code >= 500:
		return nil, pass.Skip(fmt.Sprintf("Vercel answered %d %s for %s visits; the next slot retries", code, vercelError(body), w.label()))
	case code != http.StatusOK && w.Span == raw.DaySpan && w.Endpoint == raw.Count:
		w.Status, w.Error = code, vercelError(body)
		return nil, nil
	case code != http.StatusOK:
		return nil, fmt.Errorf("asking Vercel for %s visits: %d %s", w.label(), code, vercelError(body))
	case len(body) > maxBody || !json.Valid(body):
		return nil, fmt.Errorf("asking Vercel for %s visits: the answer is not JSON of at most %d bytes", w.label(), maxBody)
	}
	return body, nil
}

func (w window) label() string {
	if w.Span == raw.SinceSpan {
		return "since " + w.since.Format(time.DateOnly)
	}
	return w.since.Format(time.DateOnly)
}

func vercelError(body []byte) string {
	var e struct {
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if json.Unmarshal(body, &e) != nil || e.Error.Code == "" {
		return "with no error code"
	}
	return e.Error.Code + ": " + e.Error.Message
}

type archived struct {
	At      string `json:"at"`
	Queries []struct {
		Span     raw.Span        `json:"span"`
		Endpoint string          `json:"endpoint"`
		Since    string          `json:"since"`
		Until    string          `json:"until"`
		Status   int             `json:"status"`
		Error    string          `json:"error"`
		Response json.RawMessage `json:"response"`
	} `json:"queries"`
}

type counts struct {
	RequestPath string   `json:"requestPath"`
	Visitors    *float64 `json:"visitors"`
	Pageviews   *float64 `json:"pageviews"`
}

type answer struct {
	Query struct {
		Since string `json:"since"`
	} `json:"query"`
	Data json.RawMessage `json:"data"`
}

// Parse reads an archived pass of Vercel responses. Every aggregate window is
// a completed past day inside the reach, so a data list with no row for the
// checkout page is a read of 0 visitors and 0 page views. A response with no
// data, or a null number, holds no read of that number. A refused count of an
// old day is kept as the reason the day stays missing.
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
	for _, q := range a.Queries {
		since, err1 := time.Parse(time.RFC3339Nano, q.Since)
		until, err2 := time.Parse(time.RFC3339Nano, q.Until)
		if err1 != nil || err2 != nil {
			return raw.Collected{}, fmt.Errorf("window %q to %q is not RFC 3339", q.Since, q.Until)
		}
		v := raw.Visits{Span: q.Span, Endpoint: q.Endpoint, Since: since, Until: until, ReadAt: at, Path: path}
		if q.Error != "" {
			v.Reason = fmt.Sprintf("Vercel answered %d %s", q.Status, q.Error)
			c.Visits = append(c.Visits, v)
			continue
		}
		var res answer
		if err := json.Unmarshal(q.Response, &res); err != nil {
			return raw.Collected{}, fmt.Errorf("response for %s: %w", q.Since, err)
		}
		v.VercelSince = res.Query.Since
		if len(res.Data) == 0 || string(res.Data) == "null" {
			continue
		}
		if err := numbers(&v, res.Data); err != nil {
			return raw.Collected{}, fmt.Errorf("response for %s: %w", q.Since, err)
		}
		if v.Visitors != nil || v.Pageviews != nil {
			c.Visits = append(c.Visits, v)
		}
	}
	return c, nil
}

func numbers(v *raw.Visits, data json.RawMessage) error {
	if v.Endpoint == raw.Count {
		var n counts
		if err := json.Unmarshal(data, &n); err != nil {
			return err
		}
		v.Visitors, v.Pageviews = n.Visitors, n.Pageviews
		return nil
	}
	var rows []counts
	if err := json.Unmarshal(data, &rows); err != nil {
		return err
	}
	zero := 0.0
	v.Visitors, v.Pageviews = &zero, &zero
	found := false
	for _, row := range rows {
		if row.RequestPath != "/" {
			continue
		}
		if found {
			return fmt.Errorf("two rows for /")
		}
		found = true
		v.Visitors, v.Pageviews = row.Visitors, row.Pageviews
	}
	return nil
}

var _ pass.Collector = (*Collector)(nil)

// Package instagram is the Instagram collector for the Daily pass. It reads
// the creator account's Reels and account totals from the Instagram API with
// Unified Login (graph.facebook.com) with a Business Integration System User
// access token, and parses the responses it archived under raw/instagram/.
//
// Each response is archived with every call's request (never the token), HTTP
// status and body. Insights are running totals at the moment they are read
// and can lag up to 48 hours, so each read keeps the time it was read. A Reel
// metric Instagram rejects (error 100) is dropped from the request and stays
// missing; the archived call that rejected it says why. Watch time and skip
// rate stay in the archived response only until their units are confirmed:
// Meta does not document them.
package instagram

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

const (
	Source   = "instagram"
	GraphURL = "https://graph.facebook.com"
	Version  = "v27.0"
)

// ReelMetrics are the media insights read for each due Reel.
var ReelMetrics = []string{"views", "reach", "likes", "comments", "shares", "saved", "ig_reels_avg_watch_time", "ig_reels_video_view_total_time", "reels_skip_rate", "reposts"}

// AccountMetrics are the account insights read for each whole day, besides
// follows_and_unfollows, which is read on its own with its follow_type
// breakdown.
var AccountMetrics = []string{"views", "reach", "total_interactions"}

// Deprecated are metrics Meta removed. The collector never requests them.
var Deprecated = []string{"plays", "impressions", "video_views", "clips_replays_count", "ig_reels_aggregated_all_plays_count"}

// ListedFor is how far back a pass lists Reels: an older Post is past the
// 28-day Check-in's limit and never due.
var ListedFor = content.CheckIns[len(content.CheckIns)-1].Limit

var reelNumbers = map[string]content.Metric{
	"views":                          "views",
	"reach":                          "accounts_reached",
	"likes":                          "likes",
	"comments":                       "comments",
	"shares":                         "shares",
	"saved":                          "saves",
	"ig_reels_avg_watch_time":        "",
	"ig_reels_video_view_total_time": "",
	"reels_skip_rate":                "",
	"reposts":                        "reposts",
}

// Numbers are the Post numbers the collector keeps from ReelMetrics.
func Numbers() []content.Metric {
	var out []content.Metric
	for _, m := range ReelMetrics {
		if n := reelNumbers[m]; n != "" {
			out = append(out, n)
		}
	}
	return out
}

var accountNumbers = map[string]string{"views": "views", "reach": "accounts_reached", "total_interactions": "interactions"}

func init() { raw.RegisterParser(Source, Parse) }

// Collector reads one Instagram account through api (GraphURL, or a fake in
// tests) with the token in tokenPath.
type Collector struct {
	api       string
	tokenPath string
	client    *http.Client
	token     string
	accountID string
	media     map[string]string
}

func New(api, tokenPath string, client *http.Client) *Collector {
	return &Collector{api: strings.TrimRight(api, "/"), tokenPath: tokenPath, client: client}
}

func (c *Collector) Source() string { return Source }

func (c *Collector) Platforms() []content.Platform { return []content.Platform{content.Instagram} }

const (
	reelProduct = "REELS"
	reelType    = "VIDEO"
)

const (
	kindMedia   = "media"
	kindAccount = "account"
	kindReel    = "reel"
)

type call struct {
	Kind      string          `json:"kind"`
	Day       string          `json:"day,omitempty"`
	Permalink string          `json:"permalink,omitempty"`
	Rejected  []string        `json:"rejected,omitempty"`
	Request   string          `json:"request"`
	Status    int             `json:"status"`
	Body      json.RawMessage `json:"body"`
}

type archive struct {
	ReadAt string `json:"read_at"`
	Calls  []call `json:"calls"`
}

func (c *Collector) List(now time.Time) (pass.Response, error) {
	if _, err := c.accessToken(now); err != nil {
		return pass.Response{}, err
	}
	a := archive{ReadAt: now.UTC().Format(time.RFC3339)}
	pages, err := c.listMedia(now)
	if err != nil {
		return pass.Response{}, err
	}
	a.Calls = append(a.Calls, pages...)
	today := now.In(content.Pacific)
	for _, back := range []int{1, 3} {
		y, m, d := today.Date()
		calls, err := c.accountDay(time.Date(y, m, d-back, 0, 0, 0, 0, content.Pacific))
		if err != nil {
			return pass.Response{}, err
		}
		a.Calls = append(a.Calls, calls...)
	}
	return encode("list.json", a)
}

func (c *Collector) Read(now time.Time, due []pass.Due) (pass.Response, error) {
	if _, err := c.accessToken(now); err != nil {
		return pass.Response{}, err
	}
	if c.media == nil {
		if _, err := c.listMedia(now); err != nil {
			return pass.Response{}, err
		}
	}
	a := archive{ReadAt: now.UTC().Format(time.RFC3339)}
	seen := map[string]bool{}
	for _, d := range due {
		id, ok := c.media[raw.LinkKey(d.Post.URL)]
		if !ok || seen[id] {
			continue
		}
		seen[id] = true
		calls, err := c.reelInsights(id, d.Post.URL)
		if err != nil {
			return pass.Response{}, err
		}
		a.Calls = append(a.Calls, calls...)
	}
	if len(a.Calls) == 0 {
		return pass.Response{}, nil
	}
	return encode("read.json", a)
}

func (c *Collector) reelInsights(id, permalink string) ([]call, error) {
	var calls []call
	ask := func(metrics []string) (call, *apiError, error) {
		cl, err := c.get("/"+Version+"/"+id+"/insights", url.Values{"metric": {strings.Join(metrics, ",")}}, nil)
		cl.Kind, cl.Permalink = kindReel, permalink
		var api *apiError
		if errors.As(err, &api) && api.code == invalidParameter {
			return cl, api, nil
		}
		return cl, nil, err
	}
	metrics := slices.Clone(ReelMetrics)
	for len(metrics) > 0 {
		cl, rejected, err := ask(metrics)
		if err != nil {
			return nil, err
		}
		if rejected == nil {
			return append(calls, cl), nil
		}
		named := slices.DeleteFunc(slices.Clone(metrics), func(m string) bool {
			return !regexp.MustCompile(`\b` + regexp.QuoteMeta(m) + `\b`).MatchString(rejected.message)
		})
		if len(named) == 1 || len(metrics) == 1 {
			cl.Rejected = slices.Clone(metrics[:1])
			if len(named) == 1 {
				cl.Rejected = named
			}
			calls = append(calls, cl)
			metrics = slices.DeleteFunc(metrics, func(m string) bool { return m == cl.Rejected[0] })
			continue
		}
		calls = append(calls, cl)
		for _, m := range metrics {
			one, rejected, err := ask([]string{m})
			if err != nil {
				return nil, err
			}
			if rejected != nil {
				one.Rejected = []string{m}
			}
			calls = append(calls, one)
		}
		return calls, nil
	}
	return calls, nil
}

type mediaPage struct {
	Data []struct {
		ID               string `json:"id"`
		MediaType        string `json:"media_type"`
		MediaProductType string `json:"media_product_type"`
		Permalink        string `json:"permalink"`
		Timestamp        string `json:"timestamp"`
	} `json:"data"`
	Paging struct {
		Cursors struct {
			After string `json:"after"`
		} `json:"cursors"`
		Next string `json:"next"`
	} `json:"paging"`
}

func (c *Collector) listMedia(now time.Time) ([]call, error) {
	if c.accountID == "" {
		var accounts struct {
			Data []struct {
				ID       string `json:"id"`
				Username string `json:"username"`
			} `json:"data"`
		}
		cl, err := c.get("/"+Version+"/me/assigned_instagram_accounts", url.Values{"fields": {"id,username"}}, &accounts)
		if err != nil {
			return nil, err
		}
		if len(accounts.Data) != 1 || accounts.Data[0].ID == "" {
			return nil, loginAgain("the token in %s covers %d Instagram accounts (%s); connect exactly one", TokenFile, len(accounts.Data), readable(cl.Request))
		}
		c.accountID = accounts.Data[0].ID
	}
	cutoff := now.Add(-ListedFor)
	media := map[string]string{}
	var calls []call
	q := url.Values{"fields": {"id,media_type,media_product_type,permalink,timestamp"}, "limit": {"50"}}
	for {
		var page mediaPage
		cl, err := c.get("/"+Version+"/"+c.accountID+"/media", q, &page)
		var api *apiError
		if errors.As(err, &api) && api.code == invalidParameter && strings.Contains(q.Get("fields"), "media_product_type") {
			cl.Kind = kindMedia
			calls = append(calls, cl)
			q.Set("fields", "id,media_type,permalink,timestamp")
			continue
		}
		if err != nil {
			return nil, err
		}
		cl.Kind = kindMedia
		calls = append(calls, cl)
		older := false
		for _, m := range page.Data {
			if isReel(m.MediaType, m.MediaProductType, m.Permalink) {
				media[raw.LinkKey(m.Permalink)] = m.ID
			}
			if t, err := parseTimestamp(m.Timestamp); err == nil && t.Before(cutoff) {
				older = true
			}
		}
		if older || page.Paging.Next == "" || page.Paging.Cursors.After == "" {
			break
		}
		q.Set("after", page.Paging.Cursors.After)
	}
	c.media = media
	return calls, nil
}

func (c *Collector) accountDay(day time.Time) ([]call, error) {
	y, m, d := day.Date()
	window := url.Values{
		"period":      {"day"},
		"metric_type": {"total_value"},
		"since":       {strconv.FormatInt(day.Unix(), 10)},
		"until":       {strconv.FormatInt(time.Date(y, m, d+1, 0, 0, 0, 0, content.Pacific).Unix()-1, 10)},
	}
	var calls []call
	for _, q := range []url.Values{
		{"metric": {strings.Join(AccountMetrics, ",")}},
		{"metric": {"follows_and_unfollows"}, "breakdown": {"follow_type"}},
	} {
		for k, v := range window {
			q[k] = v
		}
		cl, err := c.get("/"+Version+"/"+c.accountID+"/insights", q, nil)
		if err := keepGoing(err); err != nil {
			return nil, err
		}
		cl.Kind, cl.Day = kindAccount, day.Format(time.DateOnly)
		calls = append(calls, cl)
	}
	return calls, nil
}

func keepGoing(err error) error {
	var api *apiError
	if errors.As(err, &api) && api.code == invalidParameter {
		return nil
	}
	return err
}

func isReel(mediaType, product, permalink string) bool {
	if permalink == "" {
		return false
	}
	if product != "" {
		return product == reelProduct
	}
	return mediaType == reelType && strings.Contains(permalink, "/reel/")
}

func parseTimestamp(s string) (time.Time, error) {
	return time.Parse("2006-01-02T15:04:05-0700", s)
}

type graphError struct {
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
		Code    int    `json:"code"`
	} `json:"error"`
}

const invalidParameter = 100

func skipFor(code int, where, message string) error {
	switch {
	case code == 190:
		return loginAgain("Instagram refused the token in %s: %s: %s", TokenFile, where, message)
	case code == 102:
		return loginAgain("Instagram ended the session: %s: %s", where, message)
	case code == 10 || code >= 200 && code <= 299:
		return pass.Skip("check the app's permissions: " + where + ": " + message)
	case code == 4 || code == 17 || code == 32 || code == 613:
		return pass.Skip("Instagram rate limit; the next slot retries: " + where + ": " + message)
	}
	return nil
}

func readable(shown string) string {
	if s, err := url.QueryUnescape(shown); err == nil {
		return "GET " + s
	}
	return "GET " + shown
}

type apiError struct {
	request string
	status  int
	code    int
	message string
}

func (e *apiError) Error() string {
	return fmt.Sprintf("instagram: %s: %d %s", readable(e.request), e.status, e.message)
}

const maxBody = 16 << 20

func (c *Collector) get(path string, q url.Values, into any) (call, error) {
	shown := path
	if len(q) > 0 {
		shown += "?" + q.Encode()
	}
	full := url.Values{"access_token": {c.token}}
	for k, v := range q {
		full[k] = v
	}
	resp, err := c.client.Get(c.api + path + "?" + full.Encode())
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return call{}, fmt.Errorf("instagram: %s: %s", readable(shown), c.redact([]byte(err.Error())))
	}
	defer func() { _ = resp.Body.Close() }()
	b, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return call{}, fmt.Errorf("instagram: %s: %s", readable(shown), c.redact([]byte(err.Error())))
	}
	b = c.redact(b)
	cl := call{Request: shown, Status: resp.StatusCode, Body: asJSON(b)}
	if resp.StatusCode != http.StatusOK {
		var g graphError
		_ = json.Unmarshal(b, &g)
		if g.Error != nil {
			if err := skipFor(g.Error.Code, readable(shown), g.Error.Message); err != nil {
				return call{}, err
			}
		}
		e := &apiError{request: shown, status: resp.StatusCode, message: http.StatusText(resp.StatusCode)}
		if g.Error != nil {
			e.code, e.message = g.Error.Code, g.Error.Message
		}
		return cl, e
	}
	if into != nil {
		if err := json.Unmarshal(b, into); err != nil {
			return call{}, fmt.Errorf("instagram: %s: %w", readable(shown), err)
		}
	}
	return cl, nil
}

func (c *Collector) redact(b []byte) []byte {
	if c.token == "" {
		return b
	}
	for _, t := range []string{c.token, url.QueryEscape(c.token)} {
		b = bytes.ReplaceAll(b, []byte(t), []byte("REDACTED"))
	}
	return b
}

func asJSON(b []byte) json.RawMessage {
	if json.Valid(b) {
		return b
	}
	s, _ := json.Marshal(string(b))
	return s
}

func encode(name string, a archive) (pass.Response, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	err := enc.Encode(a)
	return pass.Response{Name: name, Body: buf.Bytes()}, err
}

type insights struct {
	Data []struct {
		Name   string `json:"name"`
		Values []struct {
			Value *float64 `json:"value"`
		} `json:"values"`
		TotalValue *struct {
			Value      *float64 `json:"value"`
			Breakdowns []struct {
				Results []struct {
					DimensionValues []string `json:"dimension_values"`
					Value           *float64 `json:"value"`
				} `json:"results"`
			} `json:"breakdowns"`
		} `json:"total_value"`
	} `json:"data"`
}

// Parse reads a response the collector archived: listed Reels from media
// pages, Raw reads from Reel insights and account totals from account
// insights. A call that failed holds nothing, and a metric the response
// leaves out stays missing.
func Parse(b []byte, path string) (raw.Collected, error) {
	var a archive
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&a); err != nil {
		return raw.Collected{}, err
	}
	at, err := time.Parse(time.RFC3339, a.ReadAt)
	if err != nil {
		return raw.Collected{}, fmt.Errorf("read_at: %w", err)
	}
	var out raw.Collected
	reads := map[string]int{}
	for _, cl := range a.Calls {
		if cl.Status != http.StatusOK {
			continue
		}
		switch cl.Kind {
		case kindMedia:
			l, err := listed(cl.Body, at)
			if err != nil {
				return raw.Collected{}, err
			}
			out.Listed = append(out.Listed, l...)
		case kindReel:
			i, ok := reads[cl.Permalink]
			if !ok {
				i = len(out.Reads)
				reads[cl.Permalink] = i
				out.Reads = append(out.Reads, raw.Read{Path: path, URL: cl.Permalink, ReadAt: at, AsOf: at, Kind: content.Poll, Source: content.API})
			}
			if err := reelNumbersInto(&out.Reads[i].Numbers, cl); err != nil {
				return raw.Collected{}, err
			}
		case kindAccount:
			t, err := totals(cl, at, path)
			if err != nil {
				return raw.Collected{}, err
			}
			out.Totals = append(out.Totals, t...)
		default:
			return raw.Collected{}, fmt.Errorf("unknown call kind %q", cl.Kind)
		}
	}
	out.Reads = slices.DeleteFunc(out.Reads, func(r raw.Read) bool { return r.Numbers.Len() == 0 })
	return out, nil
}

func listed(body []byte, at time.Time) ([]raw.Listed, error) {
	var page mediaPage
	if err := json.Unmarshal(body, &page); err != nil {
		return nil, err
	}
	var out []raw.Listed
	for _, m := range page.Data {
		if !isReel(m.MediaType, m.MediaProductType, m.Permalink) {
			continue
		}
		t, err := parseTimestamp(m.Timestamp)
		if err != nil {
			return nil, fmt.Errorf("media %s timestamp: %w", m.ID, err)
		}
		if t.Before(at.Add(-ListedFor)) {
			continue
		}
		out = append(out, raw.Listed{Platform: content.Instagram, Key: m.ID, URL: m.Permalink, PublishedAt: &t})
	}
	return out, nil
}

func reelNumbersInto(n *content.Numbers, cl call) error {
	var in insights
	if err := json.Unmarshal(cl.Body, &in); err != nil {
		return fmt.Errorf("%s insights: %w", cl.Permalink, err)
	}
	for _, d := range in.Data {
		m, ok := reelNumbers[d.Name]
		if !ok {
			return fmt.Errorf("%s: unexpected metric %q", cl.Permalink, d.Name)
		}
		if m == "" || len(d.Values) == 0 || d.Values[0].Value == nil {
			continue
		}
		if v := *d.Values[0].Value; v >= 0 {
			n.Set(m, v)
		}
	}
	return nil
}

func totals(cl call, at time.Time, path string) ([]raw.AccountTotal, error) {
	day, err := time.ParseInLocation(time.DateOnly, cl.Day, content.Pacific)
	if err != nil {
		return nil, fmt.Errorf("account day: %w", err)
	}
	var in insights
	if err := json.Unmarshal(cl.Body, &in); err != nil {
		return nil, fmt.Errorf("account insights %s: %w", cl.Day, err)
	}
	var out []raw.AccountTotal
	add := func(metric string, v *float64) {
		if v != nil && *v >= 0 && !slices.ContainsFunc(out, func(t raw.AccountTotal) bool { return t.Metric == metric }) {
			out = append(out, raw.AccountTotal{Platform: content.Instagram, Metric: metric, Value: *v, From: day, Through: day, ReadAt: at, Source: content.API, Path: path})
		}
	}
	for _, d := range in.Data {
		if d.TotalValue == nil {
			continue
		}
		if d.Name == "follows_and_unfollows" {
			for _, b := range d.TotalValue.Breakdowns {
				for _, r := range b.Results {
					if len(r.DimensionValues) == 1 && r.DimensionValues[0] != "" {
						add("follows_and_unfollows_"+strings.ToLower(r.DimensionValues[0]), r.Value)
					}
				}
			}
			continue
		}
		if name, ok := accountNumbers[d.Name]; ok {
			add(name, d.TotalValue.Value)
		}
	}
	return out, nil
}

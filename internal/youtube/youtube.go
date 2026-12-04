// Package youtube is the Daily pass's YouTube collector. It signs in with the
// OAuth client and refresh token in the credential folder (SecretPattern and
// TokenFile), refreshing the access token on every pass, and reads Darrell's
// own channel:
//
//   - List: the uploads playlist (each public Post's link and publish time);
//     the type (Short, long-form or live, from creatorContentType) of every
//     upload Typed does not already name, one playback details report per
//     video, since a type never changes (a video with no views yet has none;
//     developers.google.com/youtube/analytics/dimensions lists SHORTS,
//     VIDEO_ON_DEMAND and LIVE_STREAM, which the API returns as shorts,
//     videoOnDemand and liveStream, so either form is read); the account's
//     daily views, watch minutes and net subscribers; the daily history of
//     every Post whose Check-in fell due in the last two weeks; and, for each
//     live Post whose 7d or 28d Check-in is among them, its peak and average
//     concurrent viewers, from the "Concurrent viewers (for livestreams)"
//     report (one video, metrics averageConcurrentViewers and
//     peakConcurrentViewers), as of that Check-in's day. The report is asked
//     by livestreamPosition, one row per minute of the stream: without that
//     dimension Google answers HTTP 500, though the docs allow it. So the peak
//     is the highest minute's peak, and the average is the mean of YouTube's
//     per-minute averages, each minute weighted the same. It is not YouTube's
//     own whole-stream average, which the API does not return. A minute that
//     lacks a number leaves that number missing, and no minutes leave both
//     missing; Log and the archived response say why. They join the
//     Check-in's daily read, or, when its history report failed, wait until
//     that day has arrived, as Analytics data comes 2 to 3 days late. Only
//     live Posts have them (content.TypeLimited), so the pass never counts
//     them as the Check-in's read, and the poll still runs. It also asks one
//     audience retention report per Post and arrived 7d or 28d Check-in day in
//     those two weeks that Curved does not name, from the publish day through
//     that day (Audience retention in developers.google.com/youtube/analytics/channel_reports;
//     100 points per video, per developers.google.com/youtube/analytics/dimensions).
//
// Each Analytics query is one documented channel report
// (developers.google.com/youtube/analytics/channel_reports). A report Google
// refuses leaves only its own numbers unread: the failure goes to Log and into
// the archived response, and the rest of the pass goes on.
//   - Read: views, likes and comments from the Data API for Posts with a due
//     7d or 28d Check-in. 24h views come from daily history instead.
//
// Daily history arrives 2 to 3 days late, so a Check-in's daily total and
// retention curve are kept only once every day from the publish day through
// the day the Check-in falls on has arrived; until then they stay missing,
// and a later pass fills them in.
// A day has arrived when the same List's account report has a row for it;
// Analytics leaves out a video's days with no views, so such a day counts as
// 0 for that video.
//
// List also keeps every daily file of the Reporting API's
// channel_reach_combined_a1 report (thumbnail impressions and click-through by
// traffic source; developers.google.com/youtube/reporting/v1/reports/channel_reports).
// GET /jobs finds its job (reference/rest/v1/jobs/list), POST /jobs makes it
// when missing, the collector's only write to Google (jobs/create), GET
// /jobs/{id}/reports lists every page of files (jobs.reports/list), and GET
// downloadUrl fetches each file not yet kept, only from the API's own host
// (developers.google.com/youtube/reporting/v1/reports). Columns are read by
// the header row; a date may be YYYYMMDD or YYYY-MM-DD, as the docs do not say.
// A file that fails to download or to read is logged by its report id and not
// kept, so the next pass tries it again; the rest of the pass goes on. A 401
// from any API skips the whole List, as the one token is no longer good.
//
// Every call follows a redirect only to the same scheme, host and port, so the
// Authorization header never leaves the API it was sent to. A response over
// 64 MiB is an error, never cut short.
// Each response is archived under raw/youtube/ as Google returned it, inside
// one JSON file per List or Read, and never holds a token or auth header.
package youtube

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

const Source = "youtube"

const (
	TokenEndpoint = "https://oauth2.googleapis.com/token"
	DataAPI       = "https://www.googleapis.com/youtube/v3"
	AnalyticsAPI  = "https://youtubeanalytics.googleapis.com/v2"
	ReportingAPI  = "https://youtubereporting.googleapis.com/v1"
)

const (
	historyDays = 14
	accountDays = 14
	pollBatch   = 50
	maxPages    = 200
	maxBody     = 64 << 20
)

func init() { raw.RegisterParser(Source, Parse) }

// Collector reads one channel. The URLs default to Google's; tests and the
// verification build point them at a made-up server. Log gets one line per
// Analytics report that failed, naming its dimensions and metrics. Typed
// gives the type of each video whose type is already known; nil asks for
// every video's. Curved names "<link> <Check-in>" pairs that already have a
// retention curve; nil asks for every one due.
// KeptReach names the kept reach reports; nil skips the Reporting API.
type Collector struct {
	TokenURL     string
	DataURL      string
	AnalyticsURL string
	ReportingURL string
	HTTP         *http.Client
	Log          io.Writer
	Typed        func() (map[string]content.PostType, error)
	KeptReach    func() (map[string]bool, error)
	Curved       func() (map[string]bool, error)

	root    string
	access  string
	expires time.Time
}

// New is the collector for the OAuth files in root, the credential folder (ca
// pass --credentials, by default the folder holding data/), or nil when root
// does not exist or has no client_secret*.json: YouTube is not set up there.
// root is a plain folder name, never a pattern. A root New cannot list still
// gets a collector, so the pass skips YouTube and says why.
func New(root string) (*Collector, error) {
	if secret, err := secretPath(root); secret == "" && err == nil || errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	return &Collector{
		TokenURL: TokenEndpoint, DataURL: DataAPI, AnalyticsURL: AnalyticsAPI, ReportingURL: ReportingAPI,
		HTTP: &http.Client{Timeout: time.Minute, CheckRedirect: sameOrigin},
		Log:  os.Stderr,
		root: root,
	}, nil
}

// TypedIn is a Typed that reads the store in dataDir.
func TypedIn(dataDir string) func() (map[string]content.PostType, error) {
	return func() (map[string]content.PostType, error) {
		db, err := store.Open(dataDir)
		if err != nil {
			return nil, err
		}
		defer func() { _ = db.Close() }()
		return store.ListedTypes(db, content.YouTube)
	}
}

func (c *Collector) Source() string { return Source }

func (c *Collector) Platforms() []content.Platform { return []content.Platform{content.YouTube} }

func (c *Collector) List(now time.Time) (pass.Response, error) {
	r := response{At: now.Format(time.RFC3339)}
	var err error
	if r.Channel, err = c.get(now, c.DataURL, "/channels", url.Values{"part": {"contentDetails"}, "mine": {"true"}}); err != nil {
		return pass.Response{}, err
	}
	var ch struct {
		Items []struct {
			ContentDetails struct {
				RelatedPlaylists struct {
					Uploads string `json:"uploads"`
				} `json:"relatedPlaylists"`
			} `json:"contentDetails"`
		} `json:"items"`
	}
	if err := json.Unmarshal(r.Channel, &ch); err != nil {
		return pass.Response{}, fmt.Errorf("channels: %w", err)
	}
	if len(ch.Items) == 0 || ch.Items[0].ContentDetails.RelatedPlaylists.Uploads == "" {
		return pass.Response{}, errors.New("the signed-in Google account has no YouTube channel")
	}

	var videos []upload
	q := url.Values{"part": {"contentDetails,status"}, "playlistId": {ch.Items[0].ContentDetails.RelatedPlaylists.Uploads}, "maxResults": {"50"}}
	for range maxPages {
		body, err := c.get(now, c.DataURL, "/playlistItems", q)
		if err != nil {
			return pass.Response{}, err
		}
		r.Uploads = append(r.Uploads, body)
		page, next, err := uploadsIn(body)
		if err != nil {
			return pass.Response{}, err
		}
		videos = append(videos, page...)
		if next == "" {
			break
		}
		q.Set("pageToken", next)
	}

	today := dayOf(now)
	typed := map[string]content.PostType{}
	if c.Typed != nil {
		if typed, err = c.Typed(); err != nil {
			return pass.Response{}, fmt.Errorf("reading which videos have a type: %w", err)
		}
	}
	for _, v := range videos {
		if typed[v.id] != "" {
			continue
		}
		body, ok, err := c.tryReport(now, &r, url.Values{
			"startDate": {date(dayOf(v.published))}, "endDate": {date(today)},
			"dimensions": {"creatorContentType"}, "metrics": {"views"}, "filters": {"video==" + v.id},
		})
		if err != nil {
			return pass.Response{}, err
		}
		if ok {
			r.Types = append(r.Types, typeReport{Video: v.id, Report: body})
			if typed[v.id], err = typeIn(body); err != nil {
				return pass.Response{}, fmt.Errorf("the type report of %s: %w", v.id, err)
			}
		}
	}

	if body, ok, err := c.tryReport(now, &r, url.Values{
		"startDate": {date(today.AddDate(0, 0, -accountDays))}, "endDate": {date(today.AddDate(0, 0, -1))},
		"dimensions": {"day"}, "metrics": {"views,estimatedMinutesWatched,subscribersGained,subscribersLost"}, "sort": {"day"},
	}); err != nil {
		return pass.Response{}, err
	} else if ok {
		r.Account = body
	}

	for _, v := range videos {
		last, ok := lastWanted(v.published, now, false)
		if !ok {
			continue
		}
		body, ok, err := c.tryReport(now, &r, url.Values{
			"startDate": {date(dayOf(v.published))}, "endDate": {date(last)},
			"dimensions": {"day"}, "metrics": {"views,engagedViews,shares,averageViewDuration,averageViewPercentage,subscribersGained"},
			"filters": {"video==" + v.id}, "sort": {"day"},
		})
		if err != nil {
			return pass.Response{}, err
		}
		if ok {
			r.History = append(r.History, history{Video: v.id, PublishedAt: v.published.Format(time.RFC3339), Report: body})
		}
	}

	for _, v := range videos {
		last, ok := lastWanted(v.published, now, true)
		if typed[v.id] != content.Live || !ok {
			continue
		}
		q := url.Values{
			"startDate": {date(dayOf(v.published))}, "endDate": {date(last)},
			"dimensions": {"livestreamPosition"}, "metrics": {"averageConcurrentViewers,peakConcurrentViewers"}, "filters": {"video==" + v.id},
		}
		name := reportName(q) + " filters=" + q.Get("filters")
		body, err := c.report(now, q)
		var skip *pass.SkipError
		if errors.As(err, &skip) {
			return pass.Response{}, err
		}
		if err != nil {
			c.fail(&r, name, err.Error())
			continue
		}
		_, missing, err := concurrents(body)
		if err != nil {
			c.fail(&r, name, err.Error())
			continue
		}
		for _, reason := range missing {
			c.fail(&r, name, reason)
		}
		r.Live = append(r.Live, history{Video: v.id, PublishedAt: v.published.Format(time.RFC3339), Report: body})
	}
	if err := c.readReach(now, &r); err != nil {
		return pass.Response{}, err
	}
	if err := c.curves(now, &r, videos); err != nil {
		return pass.Response{}, err
	}
	return encode("list.json", r)
}

func (c *Collector) Read(now time.Time, due []pass.Due) (pass.Response, error) {
	var ids []string
	seen := map[string]bool{}
	for _, d := range due {
		id := videoID(d.Post.URL)
		if d.CheckIn.ViewsOnly || id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return pass.Response{}, nil
	}
	r := response{At: now.Format(time.RFC3339)}
	for start := 0; start < len(ids); start += pollBatch {
		body, err := c.get(now, c.DataURL, "/videos", url.Values{"part": {"statistics"}, "id": {strings.Join(ids[start:min(start+pollBatch, len(ids))], ",")}})
		if err != nil {
			return pass.Response{}, err
		}
		r.Polls = append(r.Polls, body)
	}
	return encode("read.json", r)
}

func (c *Collector) token(now time.Time) (string, error) {
	if c.access != "" && now.Before(c.expires.Add(-time.Minute)) {
		return c.access, nil
	}
	access, expires, err := c.refresh(now)
	if err != nil {
		return "", err
	}
	c.access, c.expires = access, expires
	return access, nil
}

func (c *Collector) tryReport(now time.Time, r *response, q url.Values) (json.RawMessage, bool, error) {
	body, err := c.report(now, q)
	var skip *pass.SkipError
	if err == nil || errors.As(err, &skip) {
		return body, err == nil, err
	}
	c.fail(r, reportName(q), err.Error())
	return nil, false, nil
}

func reportName(q url.Values) string {
	return "dimensions=" + q.Get("dimensions") + " metrics=" + q.Get("metrics")
}

func (c *Collector) fail(r *response, report, reason string) {
	f := failure{Report: report, Error: reason}
	if !slices.Contains(r.Failures, f) {
		r.Failures = append(r.Failures, f)
		_, _ = fmt.Fprintf(c.Log, "youtube: the Analytics report %s failed, so its numbers are not read this pass: %s\n", f.Report, f.Error)
	}
}

func (c *Collector) report(now time.Time, q url.Values) (json.RawMessage, error) {
	q.Set("ids", "channel==MINE")
	return c.get(now, c.AnalyticsURL, "/reports", q)
}

func (c *Collector) get(now time.Time, base, path string, q url.Values) (json.RawMessage, error) {
	req, err := http.NewRequest(http.MethodGet, base+path+"?"+q.Encode(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	body, err := c.send(now, req, path)
	if err == nil && !json.Valid(body) {
		return nil, fmt.Errorf("%s: the response is not JSON", path)
	}
	return body, err
}

func (c *Collector) send(now time.Time, req *http.Request, path string) ([]byte, error) {
	access, err := c.token(now)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err == nil && len(body) > maxBody {
		err = fmt.Errorf("the response is over %d MiB", maxBody>>20)
	}
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	switch {
	case resp.StatusCode == http.StatusUnauthorized:
		c.access = ""
		return nil, pass.Skip(LogInAgain)
	case resp.StatusCode != http.StatusOK:
		var e struct {
			Error struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		_ = json.Unmarshal(body, &e)
		return nil, fmt.Errorf("%s: HTTP %d %s", path, resp.StatusCode, e.Error.Message)
	}
	return body, nil
}

func sameOrigin(req *http.Request, via []*http.Request) error {
	if from := via[0].URL; req.URL.Scheme != from.Scheme || req.URL.Host != from.Host {
		return fmt.Errorf("refused a redirect off %s", from.Host)
	}
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	return nil
}

func encode(name string, r response) (pass.Response, error) {
	b, err := json.MarshalIndent(r, "", "  ")
	return pass.Response{Name: name, Body: append(b, '\n')}, err
}

// WatchURL is the link a listed video gets.
func WatchURL(id string) string { return "https://www.youtube.com/watch?v=" + id }

func videoID(link string) string {
	if id, ok := strings.CutPrefix(raw.LinkKey(link), "youtube.com/watch?v="); ok {
		return id
	}
	return ""
}

func dayOf(t time.Time) time.Time {
	y, m, d := t.In(content.Pacific).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, content.Pacific)
}

func date(day time.Time) string { return day.Format(time.DateOnly) }

func throughDay(due time.Time) time.Time {
	return dayOf(due.Add(-time.Nanosecond))
}

func inWindow(through, now time.Time) bool {
	today := dayOf(now)
	return through.Before(today) && !through.Before(today.AddDate(0, 0, -historyDays))
}

func lastWanted(published, now time.Time, judgedFully bool) (time.Time, bool) {
	var last time.Time
	for _, c := range content.CheckIns {
		if judgedFully && c.ViewsOnly {
			continue
		}
		if d := throughDay(c.SpanFrom(published).Due); inWindow(d, now) && d.After(last) {
			last = d
		}
	}
	return last, !last.IsZero()
}

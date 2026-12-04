// Package fakeyoutube is a made-up Google for the YouTube collector: an OAuth
// token endpoint, the YouTube Data API and the YouTube Analytics API, serving
// API-shaped fixtures from a folder such as testdata/pass/youtube/. Only tests
// and the verification build use it.
//
// The folder holds channels.json, playlistItems.json and videos.json as the
// Data API returns them, and channel-days.json and video-days-<id>.json as
// Analytics reports. video-types.json is a report of video,
// creatorContentType and views rows, served one video at a time for
// dimensions=creatorContentType&filters=video==<id>, with the type in the
// camelCase Google returns (shorts, videoOnDemand, liveStream) and empty rows
// for a video with no views. live-<id>.json is one live stream's Concurrent
// viewers report: livestreamPosition (seconds into the stream, one row per
// minute), averageConcurrentViewers and peakConcurrentViewers; a missing file
// answers with no rows. Asked without livestreamPosition, which the docs
// allow, it answers HTTP 500 "An internal error has occurred.", as Google did
// on every real run. retention-<id>-<startDate>-<endDate>.json is one video's
// audience retention report, served only for its video and exact dates; its
// rows are invented and short (10 points or fewer where Google gives 100),
// and any other query gets empty rows. Every report needs YYYY-MM-DD dates,
// the end no earlier than the start. The server answers as of
// the clock it is given: uploads published later are left out, and Analytics
// rows stop ProcessedLag days before today (Pacific), as the real data
// arrives 2 to 3 days late. A report query must match a channel report
// documented at https://developers.google.com/youtube/analytics/channel_reports
// (dimensions, filters, metrics, sort and maxResults), or it is refused with
// "The query is not supported" as Google refuses it. Top videos with the
// documented optional creatorContentType dimension is refused too, as Google
// refused it on a real run. A kept report holds only the requested columns,
// sorted and cut to maxResults.
//
// The Reporting API serves reach-jobs.json plus jobs created in memory (a
// documented reach type, once), each report in reach-reports.json once its
// createTime has passed, and reach-<report id>.csv or, when absent, a header
// row alone, as Google serves a day with no data.
//
// An optional fake.json holds {"refresh": "revoked"} to make every token
// refresh fail with invalid_grant, and {"unsupported": ["<dimensions>"]} to
// refuse the reports with those dimensions, and {"fail": ["<fixture>"]} to
// answer the report served from that fixture file with HTTP 500.
package fakeyoutube

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	_ "time/tzdata"
)

const (
	ClientID     = "made-up-client.apps.example.com"
	ClientSecret = "made-up-client-secret"
	RefreshToken = "made-up-refresh-token"
	ProcessedLag = 3
	pageSize     = 2
)

var pacific = func() *time.Location {
	l, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		panic(err)
	}
	return l
}()

type Server struct {
	*httptest.Server
	dir string
	now func() time.Time

	mu        sync.Mutex
	issued    []string
	created   []reportingJob
	downloads []string
}

func Start(dir string, now func() time.Time) *Server {
	s := &Server{dir: dir, now: now}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", s.token)
	mux.HandleFunc("GET /youtube/v3/channels", s.authed(s.file("channels.json")))
	mux.HandleFunc("GET /youtube/v3/playlistItems", s.authed(s.playlistItems))
	mux.HandleFunc("GET /youtube/v3/videos", s.authed(s.videos))
	mux.HandleFunc("GET /v2/reports", s.authed(s.reports))
	s.reporting(mux)
	s.Server = httptest.NewServer(mux)
	return s
}

func (s *Server) TokenURL() string     { return s.URL + "/token" }
func (s *Server) DataURL() string      { return s.URL + "/youtube/v3" }
func (s *Server) AnalyticsURL() string { return s.URL + "/v2" }

// Issued is every access token the server has handed out.
func (s *Server) Issued() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.issued)
}

// WriteCredentials writes a made-up client secret and refresh token into
// root, named as the collector looks for them.
func WriteCredentials(root string) error {
	secret := fmt.Sprintf(`{"installed":{"client_id":%q,"client_secret":%q,"auth_uri":"https://accounts.example.com/o/oauth2/auth","token_uri":"https://oauth2.example.com/token","redirect_uris":["http://localhost"]}}`, ClientID, ClientSecret)
	if err := os.WriteFile(filepath.Join(root, "client_secret.json"), []byte(secret+"\n"), 0o600); err != nil {
		return err
	}
	tok := fmt.Sprintf(`{"access_token":"made-up-stale-access","refresh_token":%q,"scope":"https://www.googleapis.com/auth/yt-analytics.readonly https://www.googleapis.com/auth/youtube.readonly","token_type":"Bearer","expiry_date":1767225600000}`, RefreshToken)
	return os.WriteFile(filepath.Join(root, ".yt-token.json"), []byte(tok+"\n"), 0o600)
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=UTF-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func apiError(w http.ResponseWriter, code int, reason, message string) {
	writeJSON(w, code, map[string]any{"error": map[string]any{
		"code": code, "message": message, "errors": []map[string]string{{"message": message, "domain": "global", "reason": reason}},
	}})
}

func (s *Server) token(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	if r.PostForm.Get("client_id") != ClientID || r.PostForm.Get("client_secret") != ClientSecret {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client", "error_description": "The OAuth client was not found."})
		return
	}
	var f fakeConfig
	if _, err := s.load("fake.json", &f); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if r.PostForm.Get("grant_type") != "refresh_token" || r.PostForm.Get("refresh_token") != RefreshToken || f.Refresh == "revoked" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": "Token has been expired or revoked."})
		return
	}
	s.mu.Lock()
	access := fmt.Sprintf("made-up-access-%d", len(s.issued)+1)
	s.issued = append(s.issued, access)
	s.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": access, "expires_in": 3599, "token_type": "Bearer",
		"scope": "https://www.googleapis.com/auth/yt-analytics.readonly https://www.googleapis.com/auth/youtube.readonly",
	})
}

func (s *Server) authed(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		access, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		s.mu.Lock()
		known := ok && slices.Contains(s.issued, access)
		s.mu.Unlock()
		if !known {
			apiError(w, http.StatusUnauthorized, "authError", "Request had invalid authentication credentials.")
			return
		}
		h(w, r)
	}
}

func (s *Server) load(name string, v any) (bool, error) {
	b, err := os.ReadFile(filepath.Join(s.dir, name))
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, json.Unmarshal(b, v)
}

func (s *Server) file(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		var v map[string]any
		ok, err := s.load(name, &v)
		if err != nil || !ok {
			http.Error(w, fmt.Sprintf("%s: %v", name, err), http.StatusInternalServerError)
			return
		}
		writeJSON(w, http.StatusOK, v)
	}
}

type listResponse map[string]any

func (l listResponse) items() []map[string]any {
	raw, _ := l["items"].([]any)
	out := make([]map[string]any, 0, len(raw))
	for _, it := range raw {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func (s *Server) playlistItems(w http.ResponseWriter, r *http.Request) {
	var l listResponse
	if _, err := s.load("playlistItems.json", &l); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	var shown []map[string]any
	for _, it := range l.items() {
		details, _ := it["contentDetails"].(map[string]any)
		if at, ok := details["videoPublishedAt"].(string); ok {
			t, err := time.Parse(time.RFC3339, at)
			if err != nil || t.After(s.now()) {
				continue
			}
		}
		shown = append(shown, it)
	}
	start, _ := strconv.Atoi(r.URL.Query().Get("pageToken"))
	end := min(start+pageSize, len(shown))
	start = min(start, end)
	l["items"] = shown[start:end]
	l["pageInfo"] = map[string]int{"totalResults": len(shown), "resultsPerPage": pageSize}
	delete(l, "nextPageToken")
	if end < len(shown) {
		l["nextPageToken"] = strconv.Itoa(end)
	}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) videos(w http.ResponseWriter, r *http.Request) {
	var l listResponse
	if _, err := s.load("videos.json", &l); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	ids := strings.Split(r.URL.Query().Get("id"), ",")
	parts := append(strings.Split(r.URL.Query().Get("part"), ","), "kind", "etag", "id")
	var shown []map[string]any
	for _, it := range l.items() {
		if id, _ := it["id"].(string); slices.Contains(ids, id) {
			for k := range it {
				if !slices.Contains(parts, k) {
					delete(it, k)
				}
			}
			shown = append(shown, it)
		}
	}
	l["items"] = shown
	l["pageInfo"] = map[string]int{"totalResults": len(shown), "resultsPerPage": len(shown)}
	writeJSON(w, http.StatusOK, l)
}

func (s *Server) reports(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	if q.Get("ids") != "channel==MINE" {
		apiError(w, http.StatusBadRequest, "badRequest", "Unknown identifier ("+q.Get("ids")+") given in field parameters.ids.")
		return
	}
	var f fakeConfig
	if _, err := s.load("fake.json", &f); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	if err := documented(q); err != nil || slices.Contains(f.Unsupported, q.Get("dimensions")) {
		apiError(w, http.StatusBadRequest, "badRequest", "The query is not supported. Check the documentation at https://developers.google.com/youtube/analytics/v2/available_reports for a list of supported queries.")
		return
	}
	var name string
	video := filterValue(q.Get("filters"), "video")
	switch dims, filters := q.Get("dimensions"), q.Get("filters"); {
	case dims == "elapsedVideoTimeRatio":
		name = "retention-" + video + "-" + q.Get("startDate") + "-" + q.Get("endDate") + ".json"
	case dims == "creatorContentType" && strings.HasPrefix(filters, "video==") && !strings.Contains(filters, ","):
		name = "video-types.json"
	case dims == "day" && filters == "":
		name = "channel-days.json"
	case dims == "day" && strings.HasPrefix(filters, "video==") && !strings.Contains(filters, ","):
		name = "video-days-" + strings.TrimPrefix(filters, "video==") + ".json"
	case dims == "" && strings.HasPrefix(filters, "video==") && !strings.Contains(filters, ","):
		apiError(w, http.StatusInternalServerError, "internalError", "An internal error has occurred.")
		return
	case dims == "livestreamPosition" && strings.HasPrefix(filters, "video==") && !strings.Contains(filters, ","):
		name = "live-" + strings.TrimPrefix(filters, "video==") + ".json"
	default:
		apiError(w, http.StatusBadRequest, "badRequest", "The query is not supported.")
		return
	}
	if slices.Contains(f.Fail, name) {
		apiError(w, http.StatusInternalServerError, "internalError", "An internal error has occurred.")
		return
	}
	columns := append(strings.Split(q.Get("dimensions"), ","), strings.Split(q.Get("metrics"), ",")...)
	var fixture struct {
		Kind          string           `json:"kind"`
		ColumnHeaders []map[string]any `json:"columnHeaders"`
		Rows          [][]any          `json:"rows"`
	}
	found, err := s.load(name, &fixture)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	headers := make([]map[string]any, len(columns))
	from := make([]int, len(columns))
	for i, c := range columns {
		from[i] = slices.IndexFunc(fixture.ColumnHeaders, func(h map[string]any) bool { return h["name"] == c })
		if found && from[i] < 0 {
			apiError(w, http.StatusBadRequest, "badRequest", "Unknown identifier ("+c+") given in field parameters.metrics.")
			return
		}
		headers[i] = map[string]any{"name": c}
		if from[i] >= 0 {
			headers[i] = fixture.ColumnHeaders[from[i]]
		}
	}

	types := name == "video-types.json"
	maxResults, _ := strconv.Atoi(q.Get("maxResults"))
	y, m, d := s.now().In(pacific).Date()
	processed := time.Date(y, m, d-ProcessedLag, 0, 0, 0, 0, pacific).Format(time.DateOnly)
	last := min(q.Get("endDate"), processed)
	var rows [][]any
	for _, row := range fixture.Rows {
		if types && row[0] != video {
			continue
		}
		if day, _ := row[0].(string); columns[0] == "day" && (day < q.Get("startDate") || day > last) {
			continue
		}
		out := make([]any, len(columns))
		for i, f := range from {
			out[i] = row[f]
		}
		rows = append(rows, out)
	}
	if err := sortRows(rows, columns, q.Get("sort")); err != nil {
		apiError(w, http.StatusBadRequest, "badRequest", err.Error())
		return
	}
	if maxResults > 0 {
		rows = rows[:min(maxResults, len(rows))]
	}
	report := map[string]any{"kind": "youtubeAnalytics#resultTable", "columnHeaders": headers}
	report["rows"] = append([][]any{}, rows...)
	writeJSON(w, http.StatusOK, report)
}

type fakeConfig struct {
	Refresh     string   `json:"refresh"`
	Unsupported []string `json:"unsupported"`
	Fail        []string `json:"fail"`
}

var (
	activityMetrics = []string{"engagedViews", "views", "redViews", "comments", "likes", "dislikes", "videosAddedToPlaylists",
		"videosRemovedFromPlaylists", "shares", "estimatedMinutesWatched", "estimatedRedMinutesWatched", "averageViewDuration",
		"averageViewPercentage", "subscribersGained", "subscribersLost"}
	playbackMetrics   = []string{"engagedViews", "views", "redViews", "estimatedMinutesWatched", "estimatedRedMinutesWatched", "averageViewDuration", "averageViewPercentage"}
	retentionMetrics  = []string{"audienceWatchRatio", "relativeRetentionPerformance", "startedWatching", "stoppedWatching", "totalSegmentImpressions"}
	retentionFilters  = []string{"video", "audienceType", "subscribedStatus", "youtubeProduct"}
	playbackDims      = []string{"creatorContentType", "liveOrOnDemand", "subscribedStatus", "youtubeProduct"}
	concurrentDims    = []string{"", "livestreamPosition"}
	concurrentMetrics = []string{"averageConcurrentViewers", "peakConcurrentViewers"}
	topSorts          = []string{"-views", "-redViews", "-estimatedMinutesWatched", "-estimatedRedMinutesWatched", "-subscribersGained", "-subscribersLost"}
	regionFilters     = []string{"country", "province", "continent", "subContinent"}
	known             = []string{"ids", "startDate", "endDate", "dimensions", "metrics", "filters", "sort", "maxResults"}
)

func documented(q url.Values) error {
	for k := range q {
		if !slices.Contains(known, k) {
			return fmt.Errorf("parameter %s is in no documented channel report", k)
		}
		if len(q[k]) > 1 {
			return fmt.Errorf("parameter %s is given %d times", k, len(q[k]))
		}
	}
	if q.Get("startDate") == "" || q.Get("endDate") == "" || q.Get("metrics") == "" {
		return fmt.Errorf("startDate, endDate and metrics are required")
	}
	start, serr := time.Parse(time.DateOnly, q.Get("startDate"))
	end, eerr := time.Parse(time.DateOnly, q.Get("endDate"))
	if serr != nil || eerr != nil || end.Before(start) {
		return fmt.Errorf("startDate and endDate must be YYYY-MM-DD, the end no earlier than the start")
	}
	metrics := strings.Split(q.Get("metrics"), ",")
	if len(slices.Compact(slices.Sorted(slices.Values(metrics)))) != len(metrics) {
		return fmt.Errorf("metrics %s names one twice", q.Get("metrics"))
	}
	var filters []string
	if q.Get("filters") != "" {
		for _, f := range strings.Split(q.Get("filters"), ";") {
			name, value, _ := strings.Cut(f, "==")
			if value == "" {
				return fmt.Errorf("filter %s has no value", name)
			}
			filters = append(filters, name)
		}
	}
	dims := strings.Split(q.Get("dimensions"), ",")
	optional := func(rest []string) bool { return len(rest) == 0 || (len(rest) == 1 && rest[0] == "creatorContentType") }
	only := func(names, allowed []string) bool {
		for _, n := range names {
			if !slices.Contains(allowed, n) {
				return false
			}
		}
		return true
	}
	switch {
	case (dims[0] == "day" || dims[0] == "month") && optional(dims[1:]):
		if !only(metrics, activityMetrics) {
			return fmt.Errorf("metrics %s on a time-based report", q.Get("metrics"))
		}
		regions, items := 0, 0
		for _, f := range filters {
			switch {
			case slices.Contains(regionFilters, f):
				regions++
			case f == "video" || f == "group":
				items++
			default:
				return fmt.Errorf("filter %s on a time-based report", f)
			}
		}
		if regions > 1 || items > 1 || q.Get("maxResults") != "" {
			return fmt.Errorf("time-based report filters or maxResults")
		}
	case len(dims) == 1 && dims[0] == "video":
		if !only(metrics, activityMetrics) {
			return fmt.Errorf("metrics %s on a top videos report", q.Get("metrics"))
		}
		for _, f := range filters {
			if !slices.Contains(regionFilters, f) {
				return fmt.Errorf("filter %s on a top videos report", f)
			}
		}
		maxResults, err := strconv.Atoi(q.Get("maxResults"))
		if len(filters) > 1 || err != nil || maxResults < 1 || maxResults > 200 || !slices.Contains(topSorts, q.Get("sort")) {
			return fmt.Errorf("a top videos report needs one documented sort and maxResults of 200 or less")
		}
	case len(dims) == 1 && slices.Contains(concurrentDims, dims[0]) && only(metrics, concurrentMetrics):
		if len(filters) != 1 || filters[0] != "video" || strings.Contains(q.Get("filters"), ",") || q.Get("sort") != "" || q.Get("maxResults") != "" {
			return fmt.Errorf("a concurrent viewers report takes one video filter and no sort or maxResults")
		}
	case len(dims) == 1 && dims[0] == "elapsedVideoTimeRatio":
		videos := 0
		for _, f := range filters {
			if f == "video" {
				videos++
			}
		}
		if videos != 1 || !only(filters, retentionFilters) || strings.Contains(q.Get("filters"), ",") || !only(metrics, retentionMetrics) || q.Get("sort") != "" || q.Get("maxResults") != "" {
			return fmt.Errorf("an audience retention report takes one video, its own filters and metrics, and no sort or maxResults")
		}
	case only(dims, playbackDims):
		regions, items := 0, 0
		for _, f := range filters {
			switch {
			case slices.Contains(regionFilters, f):
				regions++
			case f == "video" || f == "group":
				items++
			case !slices.Contains(playbackDims[1:], f):
				return fmt.Errorf("filter %s on a playback details report", f)
			}
		}
		if regions > 1 || items > 1 || q.Get("maxResults") != "" || q.Get("sort") != "" || !only(metrics, playbackMetrics) {
			return fmt.Errorf("a playback details report takes no sort or maxResults, one video and its own metrics")
		}
	default:
		return fmt.Errorf("dimensions %s", q.Get("dimensions"))
	}
	return nil
}

func filterValue(filters, name string) string {
	for _, f := range strings.Split(filters, ";") {
		if v, ok := strings.CutPrefix(f, name+"=="); ok {
			return v
		}
	}
	return ""
}

func sortRows(rows [][]any, columns []string, sort string) error {
	if sort == "" {
		return nil
	}
	type key struct {
		col  int
		desc bool
	}
	var keys []key
	for _, s := range strings.Split(sort, ",") {
		name, desc := strings.CutPrefix(s, "-")
		col := slices.Index(columns, name)
		if col < 0 {
			return fmt.Errorf("sort %s is not a requested dimension or metric", name)
		}
		keys = append(keys, key{col, desc})
	}
	slices.SortStableFunc(rows, func(a, b []any) int {
		for _, k := range keys {
			c := compare(a[k.col], b[k.col])
			if k.desc {
				c = -c
			}
			if c != 0 {
				return c
			}
		}
		return 0
	})
	return nil
}

func compare(a, b any) int {
	if x, ok := a.(float64); ok {
		y, _ := b.(float64)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
		return 0
	}
	return strings.Compare(fmt.Sprint(a), fmt.Sprint(b))
}

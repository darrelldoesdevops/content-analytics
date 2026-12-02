// Package instagramapi is a made-up Instagram API with Unified Login over a
// fixture folder such as testdata/instagram/api/, for tests and the
// verification build. Its responses are shaped like Meta's documented ones,
// with invented IDs, numbers and tokens.
//
// The folder holds tokens.json ({"accepted": [...]}; any other token gets
// error 190) and one file per response: accounts.json for
// /me/assigned_instagram_accounts, media.json (media-<after>.json for a later
// page), insights-<media id>.json, and account-<YYYY-MM-DD>.json and
// follows-<YYYY-MM-DD>.json for a Pacific day's account totals. Media insights
// are cut down to the metrics requested and media to the fields requested;
// rejected.json ({"<media id>": {"<metric>": "<message>"}}, or "media" and a
// field name for the media list) makes a request naming that metric or field
// fail with error 100 and the message. A file holding "error" is sent with status 400. A
// missing file, a request for a metric Meta removed (plays, impressions,
// video_views, clips_replays_count, ig_reels_aggregated_all_plays_count) or a
// Graph API version other than v27.0 gets error 100. These come from Meta's
// docs, never from the collector's constants. The text
// {{access_token}} in a file becomes the request's token, as in Meta's paging
// links.
package instagramapi

import (
	"bytes"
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

const graphVersion = "v27.0"

var removedMetrics = []string{"plays", "impressions", "video_views", "clips_replays_count", "ig_reels_aggregated_all_plays_count"}

var pacific = func() *time.Location {
	l, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		panic(err)
	}
	return l
}()

// Server is the made-up API. Requests lists every request it was sent, token
// included.
type Server struct {
	*httptest.Server
	dir      string
	mu       sync.Mutex
	requests []string
}

func Start(dir string) (*Server, error) {
	if _, err := os.Stat(filepath.Join(dir, "tokens.json")); err != nil {
		return nil, fmt.Errorf("made-up Instagram API: %w", err)
	}
	s := &Server{dir: dir}
	s.Server = httptest.NewServer(s)
	return s, nil
}

func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	s.requests = append(s.requests, r.URL.RequestURI())
	s.mu.Unlock()
	w.Header().Set("Content-Type", "application/json")
	q := r.URL.Query()
	var tokens struct {
		Accepted []string `json:"accepted"`
	}
	b, err := os.ReadFile(filepath.Join(s.dir, "tokens.json"))
	if err == nil {
		err = json.Unmarshal(b, &tokens)
	}
	if err != nil || !slices.Contains(tokens.Accepted, q.Get("access_token")) {
		graphError(w, "Error validating access token: Session has expired.", "OAuthException", 190)
		return
	}
	metrics := strings.Split(q.Get("metric"), ",")
	for _, m := range metrics {
		if slices.Contains(removedMetrics, m) {
			graphError(w, "(#100) "+m+" metric is no longer supported", "OAuthException", 100)
			return
		}
	}
	name, media, ok := fixture(r.URL.Path, q)
	if !ok {
		graphError(w, "Unsupported get request.", "GraphMethodException", 100)
		return
	}
	var rejected map[string]map[string]string
	if b, err := os.ReadFile(filepath.Join(s.dir, "rejected.json")); err == nil {
		_ = json.Unmarshal(b, &rejected)
	}
	asked := metrics
	if media == "" && strings.HasSuffix(r.URL.Path, "/media") {
		media, asked = "media", strings.Split(q.Get("fields"), ",")
	}
	for _, m := range asked {
		if msg, ok := rejected[media][m]; ok {
			graphError(w, msg, "OAuthException", 100)
			return
		}
	}
	if media == "media" {
		media = ""
	}
	body, err := os.ReadFile(filepath.Join(s.dir, name))
	if err != nil {
		graphError(w, "Unsupported get request.", "GraphMethodException", 100)
		return
	}
	body = bytes.ReplaceAll(body, []byte("{{access_token}}"), []byte(q.Get("access_token")))
	var probe struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(body, &probe) == nil && probe.Error != nil {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write(body)
		return
	}
	if media != "" {
		body = only(body, metrics)
	}
	if strings.HasSuffix(r.URL.Path, "/media") {
		body = fields(body, strings.Split(q.Get("fields"), ","))
	}
	_, _ = w.Write(body)
}

func fields(body []byte, want []string) []byte {
	var in map[string]json.RawMessage
	var data []map[string]json.RawMessage
	if json.Unmarshal(body, &in) != nil || json.Unmarshal(in["data"], &data) != nil {
		return body
	}
	for _, d := range data {
		for k := range d {
			if !slices.Contains(want, k) {
				delete(d, k)
			}
		}
	}
	b, err := json.Marshal(data)
	if err != nil {
		return body
	}
	in["data"] = b
	out, err := json.Marshal(in)
	if err != nil {
		return body
	}
	return out
}

func only(body []byte, metrics []string) []byte {
	var in struct {
		Data []json.RawMessage `json:"data"`
	}
	if json.Unmarshal(body, &in) != nil {
		return body
	}
	var keep []json.RawMessage
	for _, d := range in.Data {
		var named struct {
			Name string `json:"name"`
		}
		if json.Unmarshal(d, &named) == nil && slices.Contains(metrics, named.Name) {
			keep = append(keep, d)
		}
	}
	out, err := json.Marshal(map[string]any{"data": keep})
	if err != nil {
		return body
	}
	return out
}

func fixture(path string, q url.Values) (name, media string, ok bool) {
	rest, ok := strings.CutPrefix(path, "/"+graphVersion+"/")
	if !ok {
		return "", "", false
	}
	parts := strings.Split(rest, "/")
	if slices.ContainsFunc(parts, func(p string) bool { return p == "" || p != filepath.Base(p) || strings.HasPrefix(p, ".") }) {
		return "", "", false
	}
	switch {
	case len(parts) == 2 && parts[0] == "me" && parts[1] == "assigned_instagram_accounts":
		return "accounts.json", "", true
	case len(parts) == 2 && parts[1] == "media":
		if after := q.Get("after"); after != "" {
			return "media-" + after + ".json", "", true
		}
		return "media.json", "", true
	case len(parts) == 2 && parts[1] == "insights" && q.Get("since") != "":
		since, err := strconv.ParseInt(q.Get("since"), 10, 64)
		if err != nil {
			return "", "", false
		}
		day := time.Unix(since, 0).In(pacific).Format(time.DateOnly)
		if q.Get("metric") == "follows_and_unfollows" {
			return "follows-" + day + ".json", "", true
		}
		return "account-" + day + ".json", "", true
	case len(parts) == 2 && parts[1] == "insights":
		return "insights-" + parts[0] + ".json", parts[0], true
	}
	return "", "", false
}

func graphError(w http.ResponseWriter, message, kind string, code int) {
	w.WriteHeader(http.StatusBadRequest)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": map[string]any{
		"message": message, "type": kind, "code": code, "fbtrace_id": "MadeUpTrace",
	}})
}

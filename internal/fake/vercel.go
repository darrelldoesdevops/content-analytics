package fake

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

const queryPath = "/v1/query/web-analytics/visits/"

type visits struct {
	Visitors  float64 `json:"visitors"`
	Pageviews float64 `json:"pageviews"`
}

type vercelFixture struct {
	Env          map[string]string `json:"env"`
	Accepts      string            `json:"accepts"`
	Answer       int               `json:"answer"`
	CountRefuses []string          `json:"count_refuses"`
	Days         map[string]visits `json:"days"`
}

// Query is one request the made-up Vercel answered: aggregate or count, and
// its window.
type Query struct {
	Endpoint     string
	Since, Until time.Time
}

// Vercel is a made-up Vercel Web Analytics API over a fixture folder such as
// testdata/checkout/vercel/. Its vercel.json holds the .env lines the
// checkout collector is given, the token the API accepts, the visitors and
// page views of each Pacific day, the days whose visits/count it refuses with
// 402, and an optional status (for example 503) it answers everything with.
// An aggregate window covering no fixture day answers with no rows, as Vercel
// does for a path with no visits.
type Vercel struct {
	URL string
	Env map[string]string

	f     vercelFixture
	srv   *httptest.Server
	mu    sync.Mutex
	asked []Query
}

func NewVercel(dir string) (*Vercel, error) {
	b, err := os.ReadFile(filepath.Join(dir, "vercel.json"))
	if err != nil {
		return nil, err
	}
	var f vercelFixture
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	v := &Vercel{Env: f.Env, f: f}
	v.srv = httptest.NewServer(http.HandlerFunc(v.serve))
	v.URL = v.srv.URL
	return v, nil
}

func (v *Vercel) Close() { v.srv.Close() }

// Asked is every window the API was asked for, in order.
func (v *Vercel) Asked() []Query {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]Query(nil), v.asked...)
}

func vercelError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, `{"error":{"code":%q,"message":%q}}`, code, message)
}

func millis(s string) (time.Time, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	return time.UnixMilli(n).In(content.Pacific), err
}

func (v *Vercel) serve(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	endpoint, ok := strings.CutPrefix(r.URL.Path, queryPath)
	switch {
	case v.f.Answer != 0:
		vercelError(w, v.f.Answer, "internal_server_error", "Try again later")
		return
	case r.Method != http.MethodGet || !ok || (endpoint != "aggregate" && endpoint != "count"):
		vercelError(w, http.StatusNotFound, "not_found", "The requested path was not found")
		return
	case r.Header.Get("Authorization") != "Bearer "+v.f.Accepts:
		vercelError(w, http.StatusForbidden, "forbidden", "Not authorized")
		return
	case q.Get("teamId") != v.f.Env["VERCEL_TEAM_ID"] || q.Get("projectId") != v.f.Env["VERCEL_PROJECT_ID"]:
		vercelError(w, http.StatusNotFound, "not_found", "Project not found")
		return
	case q.Get("filter") != "requestPath eq '/'" || (endpoint == "aggregate") != (q.Get("by") == "requestPath"):
		vercelError(w, http.StatusBadRequest, "bad_request", "Invalid query")
		return
	}
	since, err1 := millis(q.Get("since"))
	until, err2 := millis(q.Get("until"))
	if err1 != nil || err2 != nil || !until.After(since) {
		vercelError(w, http.StatusBadRequest, "bad_request", "Invalid since or until")
		return
	}
	v.mu.Lock()
	v.asked = append(v.asked, Query{Endpoint: endpoint, Since: since, Until: until})
	v.mu.Unlock()
	if endpoint == "count" && until.Sub(since) < 24*time.Hour && slices.Contains(v.f.CountRefuses, since.Format(time.DateOnly)) {
		vercelError(w, http.StatusPaymentRequired, "payment_required", "Upgrade to query this range")
		return
	}

	var sum visits
	found := false
	for d := since; !d.After(until); d = d.AddDate(0, 0, 1) {
		if n, ok := v.f.Days[d.Format(time.DateOnly)]; ok {
			sum.Visitors += n.Visitors
			sum.Pageviews += n.Pageviews
			found = true
		}
	}
	query := fmt.Sprintf(`"query":{"since":%q,"until":%q,"filter":"requestPath eq '/'"`,
		since.UTC().Format("2006-01-02T15:04:05.000Z"), until.UTC().Format("2006-01-02T15:04:05.000Z"))
	w.Header().Set("Content-Type", "application/json")
	if endpoint == "count" {
		_, _ = fmt.Fprintf(w, `{"version":1,%s},"data":{"pageviews":%g,"visitors":%g}}`, query, sum.Pageviews, sum.Visitors)
		return
	}
	rows := "[]"
	if found {
		rows = fmt.Sprintf(`[{"requestPath":"/","pageviews":%g,"visitors":%g}]`, sum.Pageviews, sum.Visitors)
	}
	_, _ = fmt.Fprintf(w, `{"version":1,%s,"groupBy":["requestPath"],"limit":10},"data":%s}`, query, rows)
}

package fake

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

// AggregatePath is the Vercel Web Analytics endpoint the fake answers.
const AggregatePath = "/v1/query/web-analytics/visits/aggregate"

type visits struct {
	Visitors  float64 `json:"visitors"`
	Pageviews float64 `json:"pageviews"`
}

type vercelFixture struct {
	Env     map[string]string `json:"env"`
	Accepts string            `json:"accepts"`
	Days    map[string]visits `json:"days"`
}

// Query is one request the made-up Vercel answered.
type Query struct {
	Since, Until time.Time
}

// Vercel is a made-up Vercel Web Analytics API over a fixture folder such as
// testdata/checkout/vercel/. Its vercel.json holds the .env lines the
// checkout collector is given, the token the API accepts, and the visitors
// and page views of each Pacific day. A window covering no fixture day
// answers with no rows, as Vercel does for a path with no visits.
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
	switch {
	case r.Method != http.MethodGet || r.URL.Path != AggregatePath:
		vercelError(w, http.StatusNotFound, "not_found", "The requested path was not found")
		return
	case r.Header.Get("Authorization") != "Bearer "+v.f.Accepts:
		vercelError(w, http.StatusForbidden, "forbidden", "Not authorized")
		return
	case q.Get("teamId") != v.f.Env["VERCEL_TEAM_ID"] || q.Get("projectId") != v.f.Env["VERCEL_PROJECT_ID"]:
		vercelError(w, http.StatusNotFound, "not_found", "Project not found")
		return
	case q.Get("by") != "requestPath" || q.Get("filter") != "requestPath eq '/'":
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
	v.asked = append(v.asked, Query{Since: since, Until: until})
	v.mu.Unlock()

	var sum visits
	found := false
	for d := since; !d.After(until); d = d.AddDate(0, 0, 1) {
		if n, ok := v.f.Days[d.Format(time.DateOnly)]; ok {
			sum.Visitors += n.Visitors
			sum.Pageviews += n.Pageviews
			found = true
		}
	}
	rows := "[]"
	if found {
		rows = fmt.Sprintf(`[{"requestPath":"/","pageviews":%g,"visitors":%g}]`, sum.Pageviews, sum.Visitors)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"version":1,"query":{"since":%q,"until":%q,"groupBy":["requestPath"],"filter":"requestPath eq '/'","limit":10},"data":%s}`,
		since.UTC().Format("2006-01-02T15:04:05.000Z"), until.UTC().Format("2006-01-02T15:04:05.000Z"), rows)
}

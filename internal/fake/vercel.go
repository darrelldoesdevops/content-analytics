package fake

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

const (
	queryPath    = "/v1/query/web-analytics/visits/"
	vercelDirEnv = "CA_FAKE_VERCEL"
	vercelLogEnv = "CA_FAKE_VERCEL_LOG"
)

// CLIToken is the made-up login the made-up Vercel CLI mentions on stderr
// every run, so tests can check that stderr never reaches a reason or archive.
const CLIToken = "made-up-cli-token-1"

type visits struct {
	Visitors  float64 `json:"visitors"`
	Pageviews float64 `json:"pageviews"`
}

type vercelFixture struct {
	Env          map[string]string `json:"env"`
	SignedOut    bool              `json:"signed_out"`
	Hangs        bool              `json:"hangs"`
	DeviceCode   bool              `json:"device_code"`
	Scopes       []string          `json:"scopes"`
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

type logged struct {
	Endpoint string `json:"endpoint"`
	Since    int64  `json:"since"`
	Until    int64  `json:"until"`
}

// Vercel is a made-up Vercel CLI over a fixture folder such as
// testdata/checkout/vercel/: a script that runs this binary again as the CLI,
// which ServeVercelCLI answers. Its vercel.json holds the .env lines the
// checkout collector is given, the scopes its login may use (the team ID when
// empty), whether the CLI is signed out, never answers, or starts a device
// sign-in and waits, the visitors and page views of each Pacific day, the days whose visits/count
// it refuses with 402, and an optional status (403 or 503, say) it answers
// everything with. Env is the fixture's .env lines with VERCEL_CLI set to the
// script unless the fixture sets it. An aggregate window covering no fixture
// day answers with no rows, as Vercel does for a path with no visits. The
// made-up CLI refuses to run without CI=1 or with an AI-agent marker or
// VERCEL_TOKEN in its environment, and refuses a query without --scope or
// environment=production. It answers only the two endpoints and their query
// parameters listed in vercelEndpoints from Vercel's REST API pages, and
// answers anything else with 400 or 404 as Vercel does. environment is not on
// those pages; undocumentedSent holds it as an exception with its reason and
// expiry date.
type Vercel struct {
	Env map[string]string

	dir, log string
}

func NewVercel(fixture string) (*Vercel, error) {
	abs, err := filepath.Abs(fixture)
	if err != nil {
		return nil, err
	}
	f, err := readVercelFixture(abs)
	if err != nil {
		return nil, err
	}
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	dir, err := os.MkdirTemp("", "fake-vercel-")
	if err != nil {
		return nil, err
	}
	v := &Vercel{Env: map[string]string{}, dir: dir, log: filepath.Join(dir, "asked.jsonl")}
	script := fmt.Sprintf("#!/bin/sh\n%s=%s %s=%s exec %s \"$@\"\n", vercelDirEnv, shellQuote(abs), vercelLogEnv, shellQuote(v.log), shellQuote(self))
	cli := filepath.Join(dir, "vercel")
	if err := os.WriteFile(cli, []byte(script), 0o755); err != nil {
		v.Close()
		return nil, err
	}
	for k, val := range f.Env {
		v.Env[k] = val
	}
	if _, ok := v.Env["VERCEL_CLI"]; !ok {
		v.Env["VERCEL_CLI"] = cli
	}
	return v, nil
}

func (v *Vercel) Close() { _ = os.RemoveAll(v.dir) }

// Asked is every window the CLI was asked for, in order.
func (v *Vercel) Asked() []Query {
	b, err := os.ReadFile(v.log)
	if err != nil {
		return nil
	}
	var out []Query
	for _, line := range bytes.Split(bytes.TrimSpace(b), []byte("\n")) {
		var l logged
		if json.Unmarshal(line, &l) == nil {
			out = append(out, Query{Endpoint: l.Endpoint, Since: time.UnixMilli(l.Since).In(content.Pacific), Until: time.UnixMilli(l.Until).In(content.Pacific)})
		}
	}
	return out
}

// ServeVercelCLI makes this process the made-up Vercel CLI when a Vercel
// script ran it: it answers os.Args and exits. Otherwise it returns at once.
// A test binary or verification build calls it before anything else.
func ServeVercelCLI() {
	dir := os.Getenv(vercelDirEnv)
	if dir == "" {
		return
	}
	os.Exit(vercelCLI(dir, os.Getenv(vercelLogEnv), os.Args[1:], os.Stdout, os.Stderr))
}

func readVercelFixture(dir string) (vercelFixture, error) {
	var f vercelFixture
	b, err := os.ReadFile(filepath.Join(dir, "vercel.json"))
	if err != nil {
		return f, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return f, fmt.Errorf("%s: %w", dir, err)
	}
	return f, nil
}

func shellQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

type vercelEndpoint struct {
	doc    string
	params []string
}

var vercelEndpoints = map[string]vercelEndpoint{
	"aggregate": {"https://vercel.com/docs/rest-api/web-analytics/aggregates-page-views", []string{"projectId", "by", "since", "until", "limit", "filter", "teamId", "slug"}},
	"count":     {"https://vercel.com/docs/rest-api/web-analytics/counts-page-views", []string{"projectId", "since", "until", "filter", "teamId", "slug"}},
}

type exception struct {
	reason, expires, approved string
}

var undocumentedSent = map[string]exception{
	"environment": {
		reason:   "neither page lists it; the checkout collector sends environment=production since #66, and both pages say they count production by default. A documented way is environment eq 'production' in filter",
		expires:  "2027-01-31",
		approved: "waiting for Darrell on the pull request that added it",
	},
}

func documentedVercel(endpoint string, q url.Values) bool {
	for k := range q {
		if _, sent := undocumentedSent[k]; !sent && !slices.Contains(vercelEndpoints[endpoint].params, k) {
			return false
		}
	}
	return true
}

var vercelMessages = map[int]string{
	400: "One of the provided values in the request query is invalid",
	402: "Upgrade to query this range",
	403: "Not authorized",
	404: "Project not found",
}

func cliError(stderr io.Writer, status int) int {
	msg, ok := vercelMessages[status]
	if !ok {
		msg = "Response Error"
	}
	_, _ = fmt.Fprintf(stderr, "Error: %s (%d)\n", msg, status)
	return 1
}

func millis(s string) (time.Time, error) {
	n, err := strconv.ParseInt(s, 10, 64)
	return time.UnixMilli(n).In(content.Pacific), err
}

func vercelCLI(dir, log string, args []string, stdout, stderr io.Writer) int {
	f, err := readVercelFixture(dir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "Error:", err)
		return 1
	}
	_, _ = fmt.Fprintf(stderr, "> Using the saved login %s\n", CLIToken)
	if os.Getenv("CI") != "1" || os.Getenv("CLAUDECODE") != "" || os.Getenv("AI_AGENT") != "" || os.Getenv("VERCEL_TOKEN") != "" {
		_, _ = fmt.Fprintln(stderr, "Error: want CI=1 and no AI-agent marker or VERCEL_TOKEN")
		return 1
	}
	if len(args) < 2 || args[0] != "api" || !slices.Contains(args[2:], "--raw") {
		_, _ = fmt.Fprintln(stderr, "Error: want vercel api ENDPOINT --raw")
		return 1
	}
	i := slices.Index(args, "--scope")
	if i < 0 || i+1 >= len(args) {
		_, _ = fmt.Fprintln(stderr, "Error: want --scope")
		return 1
	}
	scopes := f.Scopes
	if len(scopes) == 0 {
		scopes = []string{f.Env["VERCEL_TEAM_ID"]}
	}
	switch {
	case f.DeviceCode:
		_, _ = fmt.Fprint(stderr, "> No existing credentials found. Starting login flow...\n  Visit https://vercel.com/oauth/device?user_code=MADE-UPCD\n\nWaiting for authentication...\n")
		time.Sleep(time.Minute)
		return 1
	case !slices.Contains(scopes, args[i+1]):
		_, _ = fmt.Fprintln(stderr, "Error: The specified scope does not exist")
		return 1
	case f.Hangs:
		time.Sleep(time.Minute)
		return 1
	case f.SignedOut:
		_, _ = fmt.Fprintln(stderr, "Error: No existing credentials found. Please run `vercel login` or pass `--token`")
		return 1
	case f.Answer != 0:
		return cliError(stderr, f.Answer)
	}
	u, err := url.Parse(args[1])
	if err != nil {
		return cliError(stderr, 400)
	}
	q := u.Query()
	endpoint, ok := strings.CutPrefix(u.Path, queryPath)
	switch {
	case !ok || vercelEndpoints[endpoint].doc == "":
		return cliError(stderr, 404)
	case !documentedVercel(endpoint, q):
		return cliError(stderr, 400)
	case q.Get("teamId") != f.Env["VERCEL_TEAM_ID"] || q.Get("projectId") != f.Env["VERCEL_PROJECT_ID"]:
		return cliError(stderr, 404)
	case q.Get("filter") != "requestPath eq '/'" || q.Get("environment") != "production" || (endpoint == "aggregate") != (q.Get("by") == "requestPath"):
		return cliError(stderr, 400)
	}
	since, err1 := millis(q.Get("since"))
	until, err2 := millis(q.Get("until"))
	if err1 != nil || err2 != nil || !until.After(since) {
		return cliError(stderr, 400)
	}
	if log != "" {
		line, _ := json.Marshal(logged{Endpoint: endpoint, Since: since.UnixMilli(), Until: until.UnixMilli()})
		lf, err := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err != nil {
			_, _ = fmt.Fprintln(stderr, "Error:", err)
			return 1
		}
		_, _ = lf.Write(append(line, '\n'))
		_ = lf.Close()
	}
	if endpoint == "count" && until.Sub(since) < 24*time.Hour && slices.Contains(f.CountRefuses, since.Format(time.DateOnly)) {
		return cliError(stderr, 402)
	}

	var sum visits
	found := false
	for d := since; !d.After(until); d = d.AddDate(0, 0, 1) {
		if n, ok := f.Days[d.Format(time.DateOnly)]; ok {
			sum.Visitors += n.Visitors
			sum.Pageviews += n.Pageviews
			found = true
		}
	}
	query := fmt.Sprintf(`"query":{"since":%q,"until":%q,"filter":"requestPath eq '/'"`,
		since.UTC().Format("2006-01-02T15:04:05.000Z"), until.UTC().Format("2006-01-02T15:04:05.000Z"))
	_, _ = fmt.Fprintln(stdout, "> made-up notice before the answer")
	if endpoint == "count" {
		_, _ = fmt.Fprintf(stdout, `{"version":1,%s},"data":{"pageviews":%g,"visitors":%g}}`+"\n", query, sum.Pageviews, sum.Visitors)
		return 0
	}
	rows := "[]"
	if found {
		rows = fmt.Sprintf(`[{"requestPath":"/","pageviews":%g,"visitors":%g}]`, sum.Pageviews, sum.Visitors)
	}
	_, _ = fmt.Fprintf(stdout, `{"version":1,%s,"groupBy":["requestPath"],"limit":10},"data":%s}`+"\n", query, rows)
	return 0
}

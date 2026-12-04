package fake

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestRefusesUndocumented(t *testing.T) {
	dir := t.TempDir()
	fixture := `{"env": {"VERCEL_TEAM_ID": "team_madeup", "VERCEL_PROJECT_ID": "prj_madeup"}, "days": {"2026-11-24": {"visitors": 3, "pageviews": 4}}}`
	if err := os.WriteFile(filepath.Join(dir, "vercel.json"), []byte(fixture), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CI", "1")
	for _, k := range []string{"CLAUDECODE", "AI_AGENT", "VERCEL_TOKEN"} {
		t.Setenv(k, "")
	}
	query := func(endpoint string, kv ...string) string {
		q := url.Values{"projectId": {"prj_madeup"}, "teamId": {"team_madeup"}, "since": {"1763971200000"}, "until": {"1764057599999"}, "filter": {"requestPath eq '/'"}, "environment": {"production"}}
		if endpoint == "aggregate" {
			q.Set("by", "requestPath")
		}
		for i := 0; i < len(kv); i += 2 {
			q.Set(kv[i], kv[i+1])
		}
		return queryPath + endpoint + "?" + q.Encode()
	}
	for _, c := range []struct {
		name, path, refusal string
	}{
		{"a documented aggregate", query("aggregate"), ""},
		{"a documented count", query("count"), ""},
		{"an undocumented parameter", query("aggregate", "tz", "America/Los_Angeles"), "(400)"},
		{"an undocumented parameter for count", query("count", "limit", "10"), "(400)"},
		{"an undocumented limit", query("aggregate", "limit", "junk"), "(400)"},
		{"an undocumented limit past 100", query("aggregate", "limit", "101"), "(400)"},
		{"a documented limit", query("aggregate", "limit", "100"), ""},
		{"an undocumented second by", query("aggregate") + "&by=requestPath", "(400)"},
		{"an undocumented second projectId", query("count") + "&projectId=prj_other", "(400)"},
		{"an endpoint the API does not have", query("timeseries"), "(404)"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := vercelCLI(dir, "", []string{"api", c.path, "--raw", "--scope", "team_madeup"}, &stdout, &stderr)
			if got := strings.TrimSpace(stderr.String()); (code != 0) != (c.refusal != "") || !strings.Contains(got, c.refusal) {
				t.Errorf("exit %d, stderr %q, want refusal %q", code, got, c.refusal)
			}
		})
	}
}

func exceptionProblem(name string, e exception, now time.Time) string {
	expires, err := time.ParseInLocation(time.DateOnly, e.expires, content.Pacific)
	if err != nil || e.reason == "" {
		return fmt.Sprintf("the exception for %s needs a reason and an expiry date (YYYY-MM-DD): %+v", name, e)
	}
	if e.approved != "" {
		day, ok := strings.CutPrefix(e.approved, "Darrell ")
		if _, err := time.Parse(time.DateOnly, day); !ok || err != nil {
			return fmt.Sprintf("the exception for %s has approved %q; only Darrell writes it, as \"Darrell YYYY-MM-DD\", when he merges", name, e.approved)
		}
	}
	if !now.Before(expires.AddDate(0, 0, 1)) {
		return fmt.Sprintf("the exception for %s expired at the end of %s Pacific: stop sending it, or ask Darrell to renew it (%s)", name, e.expires, e.reason)
	}
	return ""
}

func TestUndocumentedExceptionsExpire(t *testing.T) {
	for name, e := range undocumentedSent {
		if msg := exceptionProblem(name, e, time.Now()); msg != "" {
			t.Error(msg)
		}
	}

	ok := exception{reason: "made-up reason", expires: "2027-01-31"}
	for _, c := range []struct {
		name string
		e    exception
		now  string
		bad  bool
	}{
		{"unapproved before expiry", ok, "2027-01-31T23:59:00-08:00", false},
		{"approved by Darrell", exception{ok.reason, ok.expires, "Darrell 2026-12-03"}, "2027-01-01T00:00:00Z", false},
		{"past the Pacific end of day", ok, "2027-02-01T00:00:00-08:00", true},
		{"an approval written by an agent", exception{ok.reason, ok.expires, "waiting for Darrell"}, "2027-01-01T00:00:00Z", true},
		{"an approval with no date", exception{ok.reason, ok.expires, "Darrell"}, "2027-01-01T00:00:00Z", true},
		{"no reason", exception{"", ok.expires, ""}, "2027-01-01T00:00:00Z", true},
		{"no expiry", exception{ok.reason, "", ""}, "2027-01-01T00:00:00Z", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			now, err := time.Parse(time.RFC3339, c.now)
			if err != nil {
				t.Fatal(err)
			}
			if got := exceptionProblem("x", c.e, now); (got != "") != c.bad {
				t.Errorf("got %q, want a problem: %v", got, c.bad)
			}
		})
	}
}

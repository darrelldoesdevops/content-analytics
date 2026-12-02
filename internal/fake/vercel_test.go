package fake

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestUndocumentedExceptionsExpire(t *testing.T) {
	for name, e := range undocumentedSent {
		expires, err := time.Parse(time.DateOnly, e.expires)
		if err != nil || e.reason == "" || e.approved == "" {
			t.Errorf("%s needs a reason, an approval and an expiry date (YYYY-MM-DD): %+v", name, e)
			continue
		}
		if time.Now().After(expires) {
			t.Errorf("the exception for %s expired on %s: stop sending it, or ask Darrell to renew it (%s)", name, e.expires, e.reason)
		}
	}
}

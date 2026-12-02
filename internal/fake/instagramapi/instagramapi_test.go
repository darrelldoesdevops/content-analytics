package instagramapi_test

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/fake/instagramapi"
)

func TestRefusesUndocumented(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"tokens.json":           `{"accepted": ["made-up-token"]}`,
		"accounts.json":         `{"data": [{"id": "17800000000000001", "username": "made_up"}]}`,
		"insights-1790001.json": `{"data": [{"name": "views", "values": [{"value": 12}]}]}`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, err := instagramapi.Start(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for _, c := range []struct {
		name, path, metric, token string
		code                      int
	}{
		{"a documented request", "/v27.0/1790001/insights", "views", "made-up-token", 0},
		{"a metric Meta removed", "/v27.0/1790001/insights", "views,impressions", "made-up-token", 100},
		{"another Graph API version", "/v19.0/me/assigned_instagram_accounts", "", "made-up-token", 100},
		{"an edge the API does not have", "/v27.0/me/friends", "", "made-up-token", 100},
		{"a token Meta never issued", "/v27.0/me/assigned_instagram_accounts", "", "made-up-other", 190},
	} {
		t.Run(c.name, func(t *testing.T) {
			q := url.Values{"access_token": {c.token}}
			if c.metric != "" {
				q.Set("metric", c.metric)
			}
			res, err := http.Get(s.URL + c.path + "?" + q.Encode())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			var body struct {
				Error struct {
					Code int `json:"code"`
				} `json:"error"`
			}
			if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Error.Code != c.code {
				t.Errorf("error code %d (HTTP %d), want %d", body.Error.Code, res.StatusCode, c.code)
			}
		})
	}
}

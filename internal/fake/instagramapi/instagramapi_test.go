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
		"tokens.json":             `{"accepted": ["made-up-token"]}`,
		"accounts.json":           `{"data": [{"id": "17800000000000001", "username": "made_up"}]}`,
		"media.json":              `{"data": [{"id": "1790001", "permalink": "https://www.instagram.com/reel/MadeUp/"}]}`,
		"insights-1790001.json":   `{"data": [{"name": "views", "values": [{"value": 12}]}]}`,
		"account-2026-01-10.json": `{"data": [{"name": "views", "total_value": {"value": 30}}]}`,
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
	day := url.Values{"period": {"day"}, "metric_type": {"total_value"}, "since": {"1768032000"}, "until": {"1768118399"}}
	with := func(q url.Values, kv ...string) url.Values {
		out := url.Values{}
		for k, v := range q {
			out[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			out.Set(kv[i], kv[i+1])
		}
		return out
	}
	for _, c := range []struct {
		name, path, token string
		q                 url.Values
		code              int
	}{
		{"a documented request", "/v27.0/1790001/insights", "made-up-token", url.Values{"metric": {"views"}}, 0},
		{"a documented account day", "/v27.0/17800000000000001/insights", "made-up-token", with(day, "metric", "views"), 0},
		{"documented media fields", "/v27.0/17800000000000001/media", "made-up-token", url.Values{"fields": {"id,permalink"}, "limit": {"50"}}, 0},
		{"a metric Meta removed", "/v27.0/1790001/insights", "made-up-token", url.Values{"metric": {"views,plays"}}, 100},
		{"an undocumented metric", "/v27.0/1790001/insights", "made-up-token", url.Values{"metric": {"views,profile_visits"}}, 100},
		{"an undocumented metric for the account", "/v27.0/17800000000000001/insights", "made-up-token", with(day, "metric", "saved"), 100},
		{"an undocumented parameter", "/v27.0/1790001/insights", "made-up-token", url.Values{"metric": {"views"}, "date_preset": {"today"}}, 100},
		{"an undocumented parameter on the media list", "/v27.0/17800000000000001/media", "made-up-token", url.Values{"fields": {"id"}, "order": {"reverse_chronological"}}, 100},
		{"an undocumented metric in a repeated key", "/v27.0/1790001/insights", "made-up-token", url.Values{"metric": {"views", "plays"}}, 100},
		{"an undocumented field in a repeated key", "/v27.0/17800000000000001/media", "made-up-token", url.Values{"fields": {"id", "play_count"}}, 100},
		{"an undocumented field", "/v27.0/17800000000000001/media", "made-up-token", url.Values{"fields": {"id,play_count"}}, 100},
		{"an undocumented period", "/v27.0/17800000000000001/insights", "made-up-token", with(day, "metric", "views", "period", "days_28"), 100},
		{"another Graph API version", "/v19.0/me/assigned_instagram_accounts", "made-up-token", nil, 100},
		{"an edge the API does not have", "/v27.0/me/friends", "made-up-token", nil, 100},
		{"a token Meta never issued", "/v27.0/me/assigned_instagram_accounts", "made-up-other", nil, 190},
	} {
		t.Run(c.name, func(t *testing.T) {
			q := with(c.q, "access_token", c.token)
			res, err := http.Get(s.URL + c.path + "?" + q.Encode())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = res.Body.Close() }()
			var body struct {
				Error struct {
					Code    int    `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.NewDecoder(res.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Error.Code != c.code {
				t.Errorf("error code %d (HTTP %d, %q), want %d", body.Error.Code, res.StatusCode, body.Error.Message, c.code)
			}
		})
	}
}

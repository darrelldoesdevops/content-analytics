package fakeyoutube

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestRefusesUndocumented(t *testing.T) {
	s := Start(t.TempDir(), func() time.Time { return time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC) })
	defer s.Close()
	res, err := http.PostForm(s.TokenURL(), url.Values{"client_id": {ClientID}, "client_secret": {ClientSecret}, "grant_type": {"refresh_token"}, "refresh_token": {RefreshToken}})
	if err != nil {
		t.Fatal(err)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	err = json.NewDecoder(res.Body).Decode(&tok)
	_ = res.Body.Close()
	if err != nil || tok.AccessToken == "" {
		t.Fatalf("no access token: %v", err)
	}
	report := func(ids, metrics string) string {
		q := url.Values{"ids": {ids}, "startDate": {"2026-01-01"}, "endDate": {"2026-01-13"}, "dimensions": {"day"}, "sort": {"day"}, "metrics": {metrics}}
		return s.AnalyticsURL() + "/reports?" + q.Encode()
	}
	for _, c := range []struct {
		name, url string
		status    int
	}{
		{"a documented report", report("channel==MINE", "views"), http.StatusOK},
		{"an undocumented metric", report("channel==MINE", "impressions"), http.StatusBadRequest},
		{"an undocumented metric in a repeated key", report("channel==MINE", "views") + "&metrics=impressions", http.StatusBadRequest},
		{"another channel", report("channel==UCmadeup", "views"), http.StatusBadRequest},
		{"an endpoint the API does not have", s.DataURL() + "/comments", http.StatusNotFound},
	} {
		t.Run(c.name, func(t *testing.T) {
			req, err := http.NewRequest(http.MethodGet, c.url, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Authorization", "Bearer "+tok.AccessToken)
			res, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			if res.StatusCode != c.status {
				t.Errorf("HTTP %d, want %d", res.StatusCode, c.status)
			}
		})
	}
}

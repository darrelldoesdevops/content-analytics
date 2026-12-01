package instagram_test

import (
	"os"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/instagram"
)

func TestToken(t *testing.T) {
	t.Run("a token with no expiry is read, used and never rewritten", func(t *testing.T) {
		before := `{"access_token": "` + firstToken + `"}`
		s := newSetup(t, apiDir, ignored, before)
		if _, err := s.collector().List(passTime); err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(s.token); string(b) != before {
			t.Fatalf("token file rewritten: %s", b)
		}
		for _, r := range s.api.Requests() {
			if !strings.Contains(r, "access_token="+firstToken) || strings.Contains(r, "refresh") || strings.Contains(r, "oauth") {
				t.Errorf("request %s", r)
			}
		}
	})

	t.Run("a token that covers other than one Instagram account skips with log in again", func(t *testing.T) {
		dir := fixtureCopy(t, map[string]string{"accounts.json": `{"data": [{"id": "1", "username": "a"}, {"id": "2", "username": "b"}]}`})
		s := newSetup(t, dir, ignored, `{"access_token": "`+firstToken+`"}`)
		_, err := s.collector().List(passTime)
		if err == nil || !strings.HasPrefix(strings.TrimPrefix(err.Error(), "skipped: "), instagram.LoginAgain) || !strings.Contains(err.Error(), "covers 2 Instagram accounts") {
			t.Fatalf("err = %v", err)
		}
	})
}

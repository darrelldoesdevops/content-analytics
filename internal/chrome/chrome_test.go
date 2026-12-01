package chrome_test

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/chrome"
)

const cookieValue = "made-up-cookie-value-1c9d"

func startChrome(t *testing.T) *chrome.Chrome {
	t.Helper()
	if testing.Short() {
		t.Skip("starts Chrome")
	}
	if runtime.GOOS != "darwin" {
		t.Skip("the Daily pass runs Chrome only on Darrell's Mac")
	}
	if _, err := os.Stat("/Applications/Google Chrome.app"); err != nil {
		t.Skip("no Google Chrome installed")
	}
	c, err := chrome.Start(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	c.Wait = 2 * time.Second
	return c
}

func fakeSite() *httptest.Server {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /page", func(w http.ResponseWriter, _ *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: "sessionid", Value: cookieValue, Path: "/", MaxAge: 3600})
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, `<html><body><script>setTimeout(() => fetch("/api/insight/?id=1"), 200)</script></body></html>`)
	})
	mux.HandleFunc("GET /api/insight/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"status_code": 0, "views": 7}`)
	})
	mux.HandleFunc("GET /private", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/login?redirect_url=%2Fprivate", http.StatusFound)
	})
	mux.HandleFunc("GET /login", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "<html><body>log in</body></html>")
	})
	return httptest.NewServer(mux)
}

func TestChrome(t *testing.T) {
	c := startChrome(t)
	site := fakeSite()
	defer site.Close()

	t.Run("Open keeps the response the page loads", func(t *testing.T) {
		p, err := c.Open(site.URL+"/page", "/api/insight/")
		if err != nil || p.Status != 200 || string(p.Body) != `{"status_code": 0, "views": 7}` || p.URL != site.URL+"/page" || p.From != site.URL+"/api/insight/?id=1" {
			t.Fatalf("Open = %+v, %v", p, err)
		}
	})

	t.Run("Fetch requests from the page with its cookies", func(t *testing.T) {
		p, err := c.Fetch(site.URL + "/api/insight/?id=2")
		if err != nil || p.Status != 200 || string(p.Body) != `{"status_code": 0, "views": 7}` || p.From != site.URL+"/api/insight/?id=2" || p.URL != site.URL+"/page" {
			t.Fatalf("Fetch = %+v, %v", p, err)
		}
	})

	t.Run("a redirect to a login page shows in the URL the tab landed on", func(t *testing.T) {
		p, err := c.Open(site.URL+"/private", "/api/insight/")
		if err != nil || p.Status != 0 || !strings.HasPrefix(p.URL, site.URL+"/login") {
			t.Fatalf("Open = %+v, %v", p, err)
		}
	})

	t.Run("Cookies gives names and expiry, never values", func(t *testing.T) {
		cookies, err := c.Cookies(site.URL)
		if err != nil || len(cookies) != 1 || cookies[0].Name != "sessionid" || cookies[0].Session {
			t.Fatalf("Cookies = %+v, %v", cookies, err)
		}
		if left := time.Until(cookies[0].Expires); left < 50*time.Minute || left > time.Hour+time.Minute {
			t.Fatalf("expires in %v, want about an hour", left)
		}
		if strings.Contains(fmt.Sprintf("%+v", cookies), cookieValue) {
			t.Fatal("a cookie value came back")
		}
	})
}

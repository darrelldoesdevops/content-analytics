package chrome_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"runtime"
	"slices"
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
	c.Quiet = time.Second
	return c
}

const listPage = `<html><body>
<div id="list" style="height:200px;overflow-y:auto"><div style="height:5000px">posts</div></div>
<script>
const load = (filter, cursor) => fetch("/api/item_list/?msToken=made-up-signature", {method: "POST", body: JSON.stringify({cursor: cursor, size: 2, filter: filter})});
load("made-up-filter-value-s", 0);
load("made-up-filter-value-p", 0);
let more = true;
document.getElementById("list").addEventListener("scroll", () => { if (more) { more = false; load("made-up-filter-value-p", 2); } });
</script></body></html>`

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
	mux.HandleFunc("GET /list", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, listPage)
	})
	mux.HandleFunc("POST /api/item_list/", func(w http.ResponseWriter, r *http.Request) {
		var sent struct {
			Cursor int    `json:"cursor"`
			Filter string `json:"filter"`
		}
		_ = json.NewDecoder(r.Body).Decode(&sent)
		filter := "published"
		if sent.Filter == "made-up-filter-value-s" {
			filter = "scheduled"
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"filter":%q,"cursor":"%d"}`, filter, sent.Cursor)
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
		if err != nil || p.Status != 200 || string(p.Body) != `{"status_code": 0, "views": 7}` || p.URL != site.URL+"/page" {
			t.Fatalf("Open = %+v, %v", p, err)
		}
	})

	t.Run("Collect keeps every list response, scrolling for more, without signed params or sent values", func(t *testing.T) {
		landed, got, err := c.Collect(site.URL+"/list", "/api/item_list/")
		if err != nil || landed != site.URL+"/list" || len(got) != 3 {
			t.Fatalf("Collect = %s, %d responses, %v", landed, len(got), err)
		}
		var bodies []string
		for _, r := range got {
			if r.URL != site.URL+"/api/item_list/" || r.Status != 200 || strings.Join(r.SentKeys, ",") != "cursor,filter,size" {
				t.Fatalf("response %+v", r)
			}
			bodies = append(bodies, string(r.Body))
		}
		slices.Sort(bodies)
		if strings.Join(bodies, " ") != `{"filter":"published","cursor":"0"} {"filter":"published","cursor":"2"} {"filter":"scheduled","cursor":"0"}` {
			t.Fatalf("bodies %s", bodies)
		}
		if strings.Contains(fmt.Sprintf("%+v", got), "made-up-signature") || strings.Contains(fmt.Sprintf("%+v", got), "made-up-filter-value") {
			t.Fatal("a signed param or a sent value came back")
		}
	})

	t.Run("Collect on a logged-out page lands on the login page with nothing", func(t *testing.T) {
		landed, got, err := c.Collect(site.URL+"/private", "/api/item_list/")
		if err != nil || len(got) != 0 || !strings.HasPrefix(landed, site.URL+"/login") {
			t.Fatalf("Collect = %s, %d, %v", landed, len(got), err)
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

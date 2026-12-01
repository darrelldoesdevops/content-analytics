// Package studiofake is a made-up TikTok Studio over a fixture folder such as
// testdata/tiktok/studio/, served on a local port, and a tiktok.Browser that
// reaches it over plain HTTP carrying a made-up session cookie and token
// header. Only tests and the verification build (ca pass --tiktok-fake DIR)
// use it.
//
// The folder holds studio.json; list.json, list-2.json and so on, the
// responses the content page loads, with list-requests.json the bodies the
// page sent for them; insight/<id>.json; and studio.zip. studio.json sets handle (the
// TIKTOK_HANDLE the collectors get), session_cookie_expires (RFC 3339; empty means
// no session cookie), logged_out ("redirect" sends every page to /login,
// "api" answers status_code 8) and download ("broken" serves an error page
// instead of the ZIP).
package studiofake

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/chrome"
	"github.com/darrelldoesdevops/content-analytics/internal/tiktok"
)

// SessionValue and TokenValue are the made-up secrets the fake browser sends
// and the fake Studio returns. Tests prove neither reaches a Raw read, the
// store or the output.
const (
	SessionValue = "made-up-session-value-7f3a9c"
	TokenValue   = "made-up-token-header-4e8b21"
	TokenHeader  = "X-Tt-Token"
)

type fixture struct {
	SessionExpires string `json:"session_cookie_expires"`
	LoggedOut      string `json:"logged_out"`
	Download       string `json:"download"`
	Handle         string `json:"handle"`
}

// Studio is a running fake: URL is its base address, and Browser reaches it.
type Studio struct {
	URL     string
	Handle  string
	Browser *Browser
	server  *httptest.Server
}

// Start serves the fixture folder dir on a local port until Close.
func Start(dir string) (*Studio, error) {
	b, err := os.ReadFile(filepath.Join(dir, "studio.json"))
	if err != nil {
		return nil, err
	}
	var f fixture
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%s: %w", dir, err)
	}
	var expires time.Time
	if f.SessionExpires != "" {
		if expires, err = time.Parse(time.RFC3339, f.SessionExpires); err != nil {
			return nil, fmt.Errorf("%s session_cookie_expires: %w", dir, err)
		}
	}
	srv := httptest.NewServer(handler(dir, f))
	jar, err := cookiejar.New(nil)
	if err != nil {
		srv.Close()
		return nil, err
	}
	u, err := url.Parse(srv.URL)
	if err != nil {
		srv.Close()
		return nil, err
	}
	if !expires.IsZero() {
		jar.SetCookies(u, []*http.Cookie{{Name: tiktok.SessionCookie, Value: SessionValue, Path: "/"}})
	}
	return &Studio{URL: srv.URL, Handle: f.Handle, server: srv, Browser: &Browser{dir: dir, client: &http.Client{Jar: jar}, expires: expires}}, nil
}

func (s *Studio) Close() { s.server.Close() }

func handler(dir string, f fixture) http.Handler {
	mux := http.NewServeMux()
	serve := func(name, contentType string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if f.LoggedOut == "api" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = io.WriteString(w, `{"status_code": 8, "status_msg": "user not login"}`)
				return
			}
			b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", contentType)
			_, _ = w.Write(b)
		}
	}
	mux.HandleFunc("GET "+tiktok.LoginPage, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "<html><body>Log in to TikTok</body></html>")
	})
	mux.HandleFunc("GET "+tiktok.ListPage, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = io.WriteString(w, "<html><body>Made-up Studio content page</body></html>")
	})
	mux.HandleFunc("GET "+tiktok.ListAPI, func(w http.ResponseWriter, r *http.Request) {
		name := "list.json"
		if n := r.URL.Query().Get("n"); n != "1" {
			name = "list-" + filepath.Base(n) + ".json"
		}
		serve(name, "application/json")(w, r)
	})
	mux.HandleFunc("GET "+tiktok.PostPage+"{id}", func(w http.ResponseWriter, r *http.Request) {
		serve("insight/"+filepath.Base(r.PathValue("id"))+".json", "application/json")(w, r)
	})
	mux.HandleFunc("GET "+tiktok.ExportPage, func(w http.ResponseWriter, r *http.Request) {
		if f.Download == "broken" {
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "<html><body>Something went wrong. Try again later.</body></html>")
			return
		}
		serve("studio.zip", "application/zip")(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.SetCookie(w, &http.Cookie{Name: tiktok.SessionCookie, Value: SessionValue, Path: "/"})
		w.Header().Set(TokenHeader, TokenValue)
		if r.URL.Path != tiktok.LoginPage {
			c, err := r.Cookie(tiktok.SessionCookie)
			if f.LoggedOut == "redirect" || err != nil || c.Value != SessionValue || r.Header.Get(TokenHeader) != TokenValue {
				http.Redirect(w, r, tiktok.LoginPage+"?redirect_url="+url.QueryEscape(r.URL.String()), http.StatusFound)
				return
			}
		}
		mux.ServeHTTP(w, r)
	})
}

// Browser reaches a Studio over plain HTTP. Open ignores match: each fake
// page answers with the response its real page would load. Every Studio
// response sets the session cookie and the token header, as a real one
// might; SecretsReturned counts the responses that carried both.
type Browser struct {
	dir             string
	client          *http.Client
	expires         time.Time
	SecretsReturned int
}

func (b *Browser) Open(page, _ string) (chrome.Page, error) { return b.get(page) }

// Collect loads page, then each response the made-up content page loads:
// list.json, list-2.json and so on, until one is missing. The sent keys
// are those of the matching body in list-requests.json.
func (b *Browser) Collect(page, _ string) (string, []chrome.Response, error) {
	p, err := b.get(page)
	if err != nil {
		return "", nil, err
	}
	if u, err := url.Parse(p.URL); err != nil || u.Path != tiktok.ListPage {
		return p.URL, nil, err
	}
	var sent []json.RawMessage
	if raw, err := os.ReadFile(filepath.Join(b.dir, "list-requests.json")); err == nil {
		if err := json.Unmarshal(raw, &sent); err != nil {
			return "", nil, fmt.Errorf("list-requests.json: %w", err)
		}
	}
	base := strings.TrimSuffix(page, tiktok.ListPage)
	var out []chrome.Response
	for n := 1; n <= 10; n++ {
		r, err := b.get(base + tiktok.ListAPI + "?n=" + strconv.Itoa(n))
		if err != nil {
			return "", nil, err
		}
		if r.Status == http.StatusNotFound {
			break
		}
		resp := chrome.Response{URL: base + tiktok.ListAPI, Status: r.Status, Body: r.Body}
		if n <= len(sent) {
			resp.SentKeys = chrome.BodyKeys(sent[n-1])
		}
		out = append(out, resp)
	}
	return p.URL, out, nil
}

func (b *Browser) Download(page string) (chrome.Page, error) { return b.get(page) }

func (b *Browser) Cookies(string) ([]chrome.Cookie, error) {
	if b.expires.IsZero() {
		return nil, nil
	}
	return []chrome.Cookie{{Name: tiktok.SessionCookie, Domain: ".tiktok.com", Expires: b.expires}}, nil
}

func (b *Browser) get(page string) (chrome.Page, error) {
	req, err := http.NewRequest(http.MethodGet, page, nil)
	if err != nil {
		return chrome.Page{}, err
	}
	req.Header.Set(TokenHeader, TokenValue)
	resp, err := b.client.Do(req)
	if err != nil {
		return chrome.Page{}, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return chrome.Page{}, err
	}
	if resp.Request == nil || resp.Request.URL == nil {
		return chrome.Page{}, errors.New("no final URL")
	}
	if resp.Header.Get(TokenHeader) == TokenValue && strings.Contains(strings.Join(resp.Header.Values("Set-Cookie"), ";"), SessionValue) {
		b.SecretsReturned++
	}
	return chrome.Page{URL: resp.Request.URL.String(), Status: resp.StatusCode, Body: body}, nil
}

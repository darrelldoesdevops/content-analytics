// Package tiktok reads Darrell's TikTok numbers from TikTok Studio through a
// logged-in browser. Collector (source tiktok) lists the account's Posts and,
// for each due Post, keeps the insight JSON that Studio's per-post page loads.
// Export (source tiktokexport) downloads Studio's Download Data ZIP at most
// once every 7 days, for account totals, net follows and LIVE days.
//
// Both skip with "log in to TikTok again" when the session cookie is missing
// or expired, when Studio sends the browser to its login page, or when
// Studio answers that nobody is logged in. Only response bodies are archived:
// no cookie value or request header passes through this package.
//
// The response shapes are those of the made-up responses in testdata/tiktok/.
// Check them against one real response before trusting a number.
package tiktok

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/chrome"
	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
)

const (
	Source       = "tiktok"
	ExportSource = "tiktokexport"

	// Home is where Studio and every Post link live.
	Home = "https://www.tiktok.com"

	// SessionCookie is the cookie whose presence and expiry say whether
	// the browser is logged in.
	SessionCookie = "sessionid"

	// LoginAgain is the reason a pass gives when TikTok is skipped for an
	// expired login.
	LoginAgain = "log in to TikTok again"

	ListPage   = "/tiktokstudio/content"
	ListAPI    = "/tiktok/creator/manage/item_list/"
	PostPage   = "/tiktokstudio/analytics/"
	InsightAPI = "/aweme/v2/data/insight/"
	ExportPage = "/tiktokstudio/download"
	LoginPage  = "/login"

	notLoggedIn = 8
)

func init() {
	raw.RegisterParser(Source, Parse)
	raw.RegisterParser(ExportSource, ParseExport)
}

// Browser is the logged-in Chrome profile (chrome.Chrome), or a fake of it.
// Open loads page in a tab and returns where the tab landed and the first
// response whose URL contains match. Collect loads page, scrolls it for
// more, and returns where the tab landed and every response whose URL
// contains match. Download loads page and returns the file it downloads.
// Cookies lists the cookies the browser would send to url, without values.
type Browser interface {
	Open(page, match string) (chrome.Page, error)
	Collect(page, match string) (string, []chrome.Response, error)
	Download(page string) (chrome.Page, error)
	Cookies(url string) ([]chrome.Cookie, error)
}

type studio struct {
	b    Browser
	base string
}

func (s studio) session(now time.Time) error {
	cookies, err := s.b.Cookies(s.base)
	if err != nil {
		return err
	}
	for _, c := range cookies {
		if c.Name != SessionCookie {
			continue
		}
		if !c.Session && !c.Expires.After(now) {
			return loggedOut("the session cookie expired on " + c.Expires.In(content.Pacific).Format(time.DateOnly))
		}
		return nil
	}
	return loggedOut("the browser has no TikTok session cookie")
}

func loggedOut(why string) error { return pass.Skip(LoginAgain + " (" + why + ")") }

func (s studio) json(page, match string) ([]byte, error) {
	p, err := s.b.Open(s.base+page, match)
	if err != nil {
		return nil, err
	}
	body, err := landed(p, page)
	if err != nil {
		return nil, err
	}
	return body, answered(page, body)
}

func answered(page string, body []byte) error {
	var status struct {
		Code *flex  `json:"status_code"`
		Msg  string `json:"status_msg"`
	}
	if err := json.Unmarshal(body, &status); err != nil {
		return fmt.Errorf("%s: the response is not JSON: %w", page, err)
	}
	code, ok := status.Code.int64()
	switch {
	case !ok:
		return fmt.Errorf("%s: the response's status_code is %s, not a number", page, describe(status.Code))
	case code == notLoggedIn:
		return loggedOut("Studio answered that nobody is logged in")
	case code != 0:
		return fmt.Errorf("%s: Studio answered status_code %d %q", page, code, status.Msg)
	}
	return nil
}

func landed(p chrome.Page, page string) ([]byte, error) {
	if u, err := url.Parse(p.URL); err == nil && strings.HasPrefix(u.Path, LoginPage) {
		return nil, loggedOut("Studio sent the browser to its login page")
	}
	switch p.Status {
	case http.StatusOK:
		return p.Body, nil
	case http.StatusUnauthorized, http.StatusForbidden:
		return nil, loggedOut(fmt.Sprintf("Studio answered HTTP %d", p.Status))
	case http.StatusNotFound:
		return nil, fmt.Errorf("%s: %w", page, errNotFound)
	case 0:
		return nil, fmt.Errorf("%s: the page loaded none of the responses it is read for; Studio may have changed", page)
	}
	return nil, fmt.Errorf("%s: Studio answered HTTP %d", page, p.Status)
}

var errNotFound = errors.New("no such Studio page (HTTP 404)")

var videoID = regexp.MustCompile(`^/@[^/]+/video/([0-9]+)$`)

// PostID is the TikTok video id in a Post link such as
// https://www.tiktok.com/@name/video/7450000000000000001, or "" for any
// other link.
func PostID(link string) string {
	u, err := url.Parse(link)
	if err != nil || strings.TrimPrefix(strings.ToLower(u.Host), "www.") != "tiktok.com" {
		return ""
	}
	m := videoID.FindStringSubmatch(strings.TrimRight(u.Path, "/"))
	if m == nil {
		return ""
	}
	return m[1]
}

func postLink(user, id string) string { return Home + "/@" + user + "/video/" + id }

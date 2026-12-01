// Package chrome drives the dedicated Chrome profile the Daily pass reads
// TikTok Studio through (and, later, Instagram): a Chrome user-data-dir at
// .chrome-profile/ beside data/, ignored by git. Chrome 136+ refuses remote
// debugging on the default profile, so the pass never touches Darrell's own.
//
// Every run uses chromedp's default flags, which include --use-mock-keychain
// and --password-store=basic, so cookies saved by one run can be read by the
// next. Darrell therefore logs in through Login, with the same flags, never
// by opening the profile in plain Chrome. No method returns a cookie value or
// a request header.
package chrome

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	neturl "net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/network"
	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
)

// ProfileDir is the profile's folder name, beside data/.
const ProfileDir = ".chrome-profile"

// Page is what a tab loaded: the URL it landed on after any redirect, and the
// status and body of the response asked for. Status 0 means no such response
// arrived.
type Page struct {
	URL    string
	Status int
	Body   []byte
}

// Cookie is one browser cookie, without its value.
type Cookie struct {
	Name    string
	Domain  string
	Expires time.Time
	Session bool
}

// Chrome is one running Chrome on a profile. Close it when done.
type Chrome struct {
	ctx    context.Context
	cancel context.CancelFunc
	Wait   time.Duration
	Quiet  time.Duration
}

// Start runs Chrome on the profile folder: headless for the Daily pass, or
// in a window for Login.
func Start(profile string, window bool) (*Chrome, error) {
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.UserDataDir(profile))
	if window {
		opts = append(opts, chromedp.VisibleWindow)
	}
	alloc, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	ctx, cancelTab := chromedp.NewContext(alloc)
	if err := chromedp.Do(ctx); err != nil {
		cancelTab()
		cancelAlloc()
		return nil, fmt.Errorf("start Chrome on %s: %w", profile, err)
	}
	return &Chrome{ctx: ctx, cancel: func() { cancelTab(); cancelAlloc() }, Wait: 30 * time.Second, Quiet: 3 * time.Second}, nil
}

// Close shuts Chrome down cleanly, so it writes its cookies to the profile
// before it exits.
func (c *Chrome) Close() error {
	err := chromedp.Cancel(c.ctx)
	c.cancel()
	return err
}

// Open loads pageURL in the tab and returns where the tab landed with the
// first response of that load whose URL contains match; a late response from
// the page before does not count. When no such response arrives within Wait,
// it returns the tab's URL with Status 0.
func (c *Chrome) Open(pageURL, match string) (Page, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.Wait)
	defer cancel()
	type response struct {
		id       network.RequestID
		loader   cdp.LoaderID
		status   int
		finished bool
	}
	var mu sync.Mutex
	var seen []*response
	changed := make(chan struct{}, 1)
	err := chromedp.Listen(ctx, func(ev any) {
		mu.Lock()
		defer mu.Unlock()
		switch e := ev.(type) {
		case *network.EventResponseReceived:
			if e.Response != nil && strings.Contains(e.Response.URL, match) {
				seen = append(seen, &response{id: e.RequestID, loader: e.LoaderID, status: int(e.Response.Status)})
			}
		case *network.EventLoadingFinished:
			for _, r := range seen {
				if r.id == e.RequestID {
					r.finished = true
					select {
					case changed <- struct{}{}:
					default:
					}
				}
			}
		}
	})
	if err != nil {
		return Page{}, err
	}
	nav, err := chromedp.Call(ctx, page.Navigate, page.NavigateParams{URL: pageURL})
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return c.landed(Page{})
	case err != nil:
		return Page{}, fmt.Errorf("open %s: %w", pageURL, err)
	case nav.ErrorText != "":
		return Page{}, fmt.Errorf("open %s: %s", pageURL, nav.ErrorText)
	}
	for {
		mu.Lock()
		var got *response
		for _, r := range seen {
			if r.finished && (r.loader == nav.LoaderID || r.loader == "") {
				got = r
				break
			}
		}
		mu.Unlock()
		if got != nil {
			body, err := c.body(got.id)
			if err != nil {
				return Page{}, fmt.Errorf("%s: read the %s response: %w", pageURL, match, err)
			}
			return c.landed(Page{Status: got.status, Body: body})
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return c.landed(Page{})
		}
	}
}

// Response is one response a page loaded: its URL without the query (which
// may hold signed parameters), status and body, and the top-level keys of the
// request body it answered, never their values.
type Response struct {
	URL      string
	Status   int
	Body     []byte
	SentKeys []string
}

// MaxScrolls caps how many times Collect scrolls a page for more responses.
const MaxScrolls = 30

const scrollDown = `(() => {
	window.scrollTo(0, document.documentElement.scrollHeight);
	let n = 0;
	for (const el of document.querySelectorAll("*")) {
		const y = getComputedStyle(el).overflowY;
		if ((y === "auto" || y === "scroll") && el.scrollHeight > el.clientHeight + 20) {
			el.scrollTop = el.scrollHeight;
			n++;
		}
	}
	return n;
})()`

// Collect loads pageURL, keeps every response of that page whose URL
// contains match, then scrolls the page, and every scrollable part of it,
// until a scroll brings no new such response or MaxScrolls is reached, as a
// person paging through the list would. It returns the URL the tab landed on
// and the responses in the order they arrived.
func (c *Chrome) Collect(pageURL, match string) (string, []Response, error) {
	ctx, cancel := context.WithTimeout(c.ctx, c.Wait+MaxScrolls*c.Quiet)
	defer cancel()
	type seen struct {
		id       network.RequestID
		loader   cdp.LoaderID
		url      string
		status   int
		finished bool
	}
	var mu sync.Mutex
	var all []*seen
	changed := make(chan struct{}, 1)
	err := chromedp.Listen(ctx, func(ev any) {
		mu.Lock()
		defer mu.Unlock()
		switch e := ev.(type) {
		case *network.EventResponseReceived:
			if e.Response != nil && strings.Contains(e.Response.URL, match) {
				all = append(all, &seen{id: e.RequestID, loader: e.LoaderID, url: e.Response.URL, status: int(e.Response.Status)})
			}
		case *network.EventLoadingFinished:
			for _, r := range all {
				if r.id == e.RequestID {
					r.finished = true
					select {
					case changed <- struct{}{}:
					default:
					}
				}
			}
		}
	})
	if err != nil {
		return "", nil, err
	}
	nav, err := chromedp.Call(ctx, page.Navigate, page.NavigateParams{URL: pageURL})
	if err != nil {
		return "", nil, fmt.Errorf("open %s: %w", pageURL, err)
	}
	if nav.ErrorText != "" {
		return "", nil, fmt.Errorf("open %s: %s", pageURL, nav.ErrorText)
	}
	finished := func() int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, r := range all {
			if r.finished && (r.loader == nav.LoaderID || r.loader == "") {
				n++
			}
		}
		return n
	}
	settle := func(first time.Duration) {
		quiet := time.NewTimer(first)
		defer quiet.Stop()
		for {
			select {
			case <-changed:
				quiet.Reset(c.Quiet)
			case <-quiet.C:
				return
			case <-ctx.Done():
				return
			}
		}
	}
	settle(c.Wait)
	for range MaxScrolls {
		before := finished()
		if before == 0 {
			break
		}
		if _, err := chromedp.Run(ctx, chromedp.Evaluate[int](scrollDown)); err != nil {
			break
		}
		settle(c.Quiet)
		if finished() == before {
			break
		}
	}
	mu.Lock()
	var keep []seen
	for _, r := range all {
		if r.finished && (r.loader == nav.LoaderID || r.loader == "") {
			keep = append(keep, *r)
		}
	}
	mu.Unlock()
	var out []Response
	for _, r := range keep {
		body, err := c.body(r.id)
		if err != nil {
			return "", nil, fmt.Errorf("%s: read a %s response: %w", pageURL, match, err)
		}
		out = append(out, Response{URL: withoutQuery(r.url), Status: r.status, Body: body, SentKeys: c.sentKeys(r.id)})
	}
	p, err := c.landed(Page{})
	return p.URL, out, err
}

func (c *Chrome) sentKeys(id network.RequestID) []string {
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	defer cancel()
	res, err := chromedp.Call(ctx, network.GetRequestPostData, network.GetRequestPostDataParams{RequestID: id})
	if err != nil {
		return nil
	}
	return BodyKeys(res.PostData)
}

// BodyKeys is the sorted top-level keys of a JSON object or a form-encoded
// request body, never their values; nil for anything else.
func BodyKeys(b []byte) []string {
	var obj map[string]json.RawMessage
	if json.Unmarshal(b, &obj) == nil {
		return slices.Sorted(maps.Keys(obj))
	}
	form, err := neturl.ParseQuery(string(b))
	if err != nil || len(form) == 0 {
		return nil
	}
	return slices.Sorted(maps.Keys(form))
}

func withoutQuery(link string) string {
	u, err := neturl.Parse(link)
	if err != nil {
		return ""
	}
	u.RawQuery, u.Fragment = "", ""
	return u.String()
}

func (c *Chrome) body(id network.RequestID) ([]byte, error) {
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	defer cancel()
	res, err := chromedp.Call(ctx, network.GetResponseBody, network.GetResponseBodyParams{RequestID: id})
	return res.Body, err
}

func (c *Chrome) landed(p Page) (Page, error) {
	ctx, cancel := context.WithTimeout(c.ctx, 10*time.Second)
	defer cancel()
	loc, err := chromedp.Run(ctx, chromedp.Location())
	if err != nil {
		return Page{}, err
	}
	p.URL = loc
	return p, nil
}

// Download is not automated yet: Studio's Download Data needs clicks whose
// selectors have not been observed.
func (c *Chrome) Download(page string) (Page, error) {
	return Page{}, fmt.Errorf("downloading from %s is not automated yet", page)
}

// Cookies lists the cookies Chrome would send to url, without their values.
func (c *Chrome) Cookies(url string) ([]Cookie, error) {
	res, err := chromedp.Call(c.ctx, network.GetCookies, network.GetCookiesParams{URLs: []string{url}})
	if err != nil {
		return nil, err
	}
	out := make([]Cookie, 0, len(res.Cookies))
	for _, k := range res.Cookies {
		ck := Cookie{Name: k.Name, Domain: k.Domain, Session: k.Session}
		if !k.Session && k.Expires > 0 && !math.IsInf(k.Expires, 0) {
			sec, frac := math.Modf(k.Expires)
			ck.Expires = time.Unix(int64(sec), int64(frac*1e9))
		}
		out = append(out, ck)
	}
	return out, nil
}

// OnDemand is a headless Chrome on a profile that starts on first use, so a
// pass with nothing to read never starts Chrome. Close it when done.
type OnDemand struct {
	profile string
	c       *Chrome
	err     error
}

func NewOnDemand(profile string) *OnDemand { return &OnDemand{profile: profile} }

func (o *OnDemand) chrome() (*Chrome, error) {
	if o.c == nil && o.err == nil {
		o.c, o.err = Start(o.profile, false)
	}
	return o.c, o.err
}

func (o *OnDemand) Open(page, match string) (Page, error) {
	c, err := o.chrome()
	if err != nil {
		return Page{}, err
	}
	return c.Open(page, match)
}

func (o *OnDemand) Collect(pageURL, match string) (string, []Response, error) {
	c, err := o.chrome()
	if err != nil {
		return "", nil, err
	}
	return c.Collect(pageURL, match)
}

func (o *OnDemand) Download(page string) (Page, error) {
	c, err := o.chrome()
	if err != nil {
		return Page{}, err
	}
	return c.Download(page)
}

func (o *OnDemand) Cookies(url string) ([]Cookie, error) {
	c, err := o.chrome()
	if err != nil {
		return nil, err
	}
	return c.Cookies(url)
}

func (o *OnDemand) Close() error {
	if o.c == nil {
		return nil
	}
	return o.c.Close()
}

// Login opens home in a window on the profile and waits until Chrome holds
// the cookie named session for it, or until wait passes. Darrell logs in by
// hand in that window.
func Login(profile, home, session string, wait time.Duration, poll time.Duration) error {
	c, err := Start(profile, true)
	if err != nil {
		return err
	}
	defer func() { _ = c.Close() }()
	if err := chromedp.Do(c.ctx, chromedp.Navigate(home)); err != nil {
		return err
	}
	deadline := time.Now().Add(wait)
	for time.Now().Before(deadline) {
		cookies, err := c.Cookies(home)
		if err != nil {
			return fmt.Errorf("the login window closed before the login finished: %w", err)
		}
		for _, k := range cookies {
			if k.Name == session {
				return nil
			}
		}
		time.Sleep(poll)
	}
	return fmt.Errorf("no login within %s", wait)
}

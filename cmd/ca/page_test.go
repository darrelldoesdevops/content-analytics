package main

import (
	"bufio"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/page"
)

func render(t *testing.T, data string, at time.Time, path string) (int, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = "127.0.0.1:8047"
	page.Handler(data, func() time.Time { return at }).ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

func shows(t *testing.T, data string, at time.Time, path string, wants ...string) string {
	t.Helper()
	code, body := render(t, data, at, path)
	if code != http.StatusOK {
		t.Fatalf("%s: %d\n%s", path, code, body)
	}
	for _, w := range wants {
		if !strings.Contains(body, w) {
			t.Errorf("%s does not show %q", path, w)
		}
	}
	if strings.Contains(body, "ZgotmplZ") {
		t.Errorf("%s holds a value html/template refused (ZgotmplZ)", path)
	}
	return body
}

func TestPageHome(t *testing.T) {
	data := batchData(t, t.TempDir())
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Host = "127.0.0.1:8047"
	page.Handler(data, func() time.Time { return dec5 }).ServeHTTP(rec, req)
	if ct := rec.Header().Get("Content-Type"); ct != "text/html; charset=utf-8" {
		t.Errorf("Content-Type %q", ct)
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("Content-Security-Policy %q", csp)
	}
	body := shows(t, data, dec5, "/",
		`<div><span>Status</span>3 due</div>`,
		`<div><span>Next</span>Dec 23 · t05 28d</div>`,
		`<a class="ev now" href="/">`,
		`<a class="ev " href="/batches/t05/check-ins/7d">`,
		`<a class="ev " href="/batches/t05/check-ins/7d/labels">`,
		`<a class="ev upcoming" href="/batches/t05/check-ins/28d">`,
		`<a class="btn" href="/batches/t02/check-ins/7d">Next question</a>`,
		`<b class="mono">83</b>`,
		`of 1,000 visitors since 2026-11-23`,
		`<a href="/pieces/t05-R6" data-drawer>R6</a>`,
	)
	if strings.Count(body, `class="ev `) != 1+3*2+1+2 {
		t.Errorf("rail: want Home, 3 due reads in two steps each, 1 upcoming and 2 past limit:\n%s", body)
	}
}

func TestPageBatchReadStepOne(t *testing.T) {
	data := batchData(t, t.TempDir())
	body := shows(t, data, dec5, "/batches/t05/check-ins/7d",
		`<div><span>Batch</span>t05</div>`,
		`<div><span>Posts read</span>0 of 7, 7 partly</div>`,
		`<div><span>Status</span>due</div>`,
		`<a class="chip on" href="?metric=views">views</a>`,
		`<a class="chip" href="?metric=follows_per_view">follows per view</a>`,
		`<circle class="dot x-b3" `,
		`>2.3×</text>`,
		`<circle class="ring" `,
		`>no baseline yet</text>`,
		`>0.9× *</text>`,
		`<details class="fold"><summary>Evidence table</summary>`,
	)
	if !regexp.MustCompile(`<a class="btn" href="/batches/t05/check-ins/7d/labels\?step1=[0-9a-f]{64}">Next question</a>`).MatchString(body) {
		t.Error("Next question does not carry step 1's digest to step 2")
	}

	t.Run("a chip picks the metric the strip plot shows", func(t *testing.T) {
		shows(t, data, dec5, "/batches/t05/check-ins/7d?metric=follows_per_view",
			`<a class="chip on" href="?metric=follows_per_view">`,
			`Benchmark: ~2% (Lana Kearney), never used to judge.`,
		)
	})

	t.Run("a previous Batch median that is missing says why", func(t *testing.T) {
		shows(t, data, dec5, "/batches/t05/check-ins/7d?metric=saves", `past limit (3)</span>`)
	})

}

func TestPageBatchReadStepTwo(t *testing.T) {
	data := batchData(t, t.TempDir())
	shows(t, data, dec5, "/batches/t05/check-ins/7d/labels",
		`<h1>Which Labels keep working?</h1>`,
		`job: <b>growth</b>`,
		`<span class="mx x-b1">1.3×</span>`,
		`<tr class="few"><td>job: <b>sales</b>`,
		`too few</span>`,
		`Left out, the same on every Piece: opening as-is, cta delivery spoken.`,
		`<span class="btn off">Next question</span>`,
	)
}

func TestPagePieceDrawer(t *testing.T) {
	data := servedData(t)
	mar28 := time.Date(2026, 3, 28, 9, 0, 0, 0, content.Pacific)
	full := shows(t, data, mar28, "/pieces/t03-Q1", `<html lang="en">`, `<aside id="drawer"`)
	part := shows(t, data, mar28, "/pieces/t03-Q1/drawer",
		`<h2>Q1</h2>`,
		`not registered</span>`,
		`<span class="mx x-b2">2.0×</span>`,
		`not yet read</span>`,
		`late, at 38.0 hours">*</sup>`,
		`thumbnail impressions 5,000`,
	)
	if strings.Contains(part, "<html") || !strings.Contains(full, strings.TrimSpace(part)) {
		t.Error("the drawer is not the Piece page's fragment")
	}
	if code, _ := render(t, data, mar28, "/pieces/nope"); code != http.StatusNotFound {
		t.Errorf("/pieces/nope: %d, want 404", code)
	}
}

func TestPagePackagingPlaceholder(t *testing.T) {
	data := servedData(t)
	mar28 := time.Date(2026, 3, 28, 9, 0, 0, 0, content.Pacific)
	shows(t, data, mar28, "/", `<a href="/posts/t03-Q1-youtube/packaging/7d">Packaging · t03-Q1-youtube</a>`)
	shows(t, data, mar28, "/posts/t03-Q1-youtube/packaging/7d",
		`The packaging read is not built yet.`,
		`<a href="/pieces/t03-Q1" data-drawer>`,
	)
}

func TestPageAssets(t *testing.T) {
	data := servedData(t)
	for path, ct := range map[string]string{"/assets/page.css": "text/css", "/assets/page.js": "text/javascript"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "127.0.0.1:8047"
		page.Handler(data, time.Now).ServeHTTP(rec, req)
		if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), ct) {
			t.Errorf("%s: %d %q", path, rec.Code, rec.Header().Get("Content-Type"))
		}
	}
}

func htmlOf(t *testing.T, h http.Handler, path string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = "127.0.0.1:8047"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d\n%s", path, rec.Code, rec.Body)
	}
	return rec.Body.String()
}

func TestPageCall(t *testing.T) {
	data := batchData(t, t.TempDir())
	h, _ := callServer(t, data, dec5)
	if !regexp.MustCompile(`<a href="/batches/t05/check-ins/7d/labels\?step1=[0-9a-f]{64}" data-step2>`).MatchString(htmlOf(t, h, "/batches/t05/check-ins/7d")) {
		t.Error("step 1 has no link to step 2 carrying its digest")
	}
	if direct := htmlOf(t, h, "/batches/t05/check-ins/7d/labels"); strings.Contains(direct, "<form") || !strings.Contains(direct, "so the Call keeps the numbers you saw there") {
		t.Error("step 2 opened without step 1 offers a Call form")
	}
	next := regexp.MustCompile(`<a class="btn" href="([^"]+)">Next question</a>`).FindStringSubmatch(htmlOf(t, h, "/batches/t05/check-ins/7d"))
	if next == nil {
		t.Fatal("step 1 has no Next question")
	}
	step2 := htmlOf(t, h, next[1])
	if !strings.Contains(step2, `href="?metric=comments&amp;step1=`) {
		t.Error("a metric chip on step 2 drops step 1's digest")
	}
	form := regexp.MustCompile(`<form class="call-form" method="post" action="([^"]+)" data-step1="/batches/t05/check-ins/7d" data-call>`).FindStringSubmatch(step2)
	if form == nil || form[1] != "/api/batches/t05/check-ins/7d/calls" {
		t.Fatalf("no Call form posting to the save-Call route:\n%s", step2)
	}
	var sent [2]string
	for i, name := range []string{"step1_digest", "step2_digest"} {
		m := regexp.MustCompile(`name="` + name + `" value="([0-9a-f]{64})"`).FindStringSubmatch(step2)
		if m == nil {
			t.Fatalf("no %s in the form", name)
		}
		sent[i] = m[1]
	}
	if want := digests(t, h, "/api/batches/t05/check-ins/7d"); sent != want {
		t.Fatalf("the form sends %v, the JSON steps give %v", sent, want)
	}
	for _, w := range []string{`<textarea id="worked" name="worked">`, `<textarea id="did_not_work" name="did_not_work">`, `<textarea id="to_repeat" name="to_repeat">`, `<option value="follows_per_view">follows per view</option>`} {
		if !strings.Contains(step2, w) {
			t.Errorf("the Call form has no %s", w)
		}
	}

	code, saved := postCall(t, h, form[1], "application/json", callBody(`"worked": "R1 & R3 held views", "did_not_work": "R4", "to_repeat": "curiosity", "moved_by": "views"`, sent))
	if code != http.StatusCreated {
		t.Fatalf("save: %d %v", code, saved)
	}
	for path, wants := range map[string][]string{
		"/batches/t05/check-ins/7d/labels": {`<div><span>Status</span>called</div>`, `<b>What worked</b>R1 &amp; R3 held views`, `Moved by views`},
		"/batches/t05/check-ins/7d":        {`<div><span>Status</span>called</div>`},
		"/":                                {`<div class="h2">Last Call</div>`, `Call · t05 7d · 2026-12-05`, `<b>What to repeat</b>curiosity`},
		"/pieces/t05-R1/drawer":            {`<b>What didn't</b>R4`},
	} {
		body := htmlOf(t, h, path)
		for _, w := range wants {
			if !strings.Contains(body, w) {
				t.Errorf("%s does not show %q", path, w)
			}
		}
	}
	if home := htmlOf(t, h, "/"); strings.Contains(home, `href="/batches/t05/check-ins/7d/labels"`) {
		t.Error("home still lists the t05 7d read after its Call")
	}

	upcoming := htmlOf(t, h, "/batches/t05/check-ins/28d/labels")
	if strings.Contains(upcoming, "<form") || !strings.Contains(upcoming, "This read is not due yet, so it takes no Call.") {
		t.Error("a read not due yet offers a Call form")
	}
}

func TestPageScreensShowEachPart(t *testing.T) {
	data := batchData(t, t.TempDir())
	shows(t, data, dec5, "/",
		`<title>Home · decision page</title>`,
		`<a class="btn" href="/batches/t02/check-ins/7d">Start with the first question</a>`,
		`<div><span>Latest Batch</span>t05 · 6 Pieces · 7 Posts</div><div><span>As of</span>Dec 5</div></div>`,
	)
	step1 := shows(t, data, dec5, "/batches/t05/check-ins/7d",
		`<title>t05 · 7d · which Posts worked? · decision page</title>`,
		`<div class="chips"><a class="chip on" href="?metric=views">views</a><a class="chip" href="?metric=follows_per_view">follows per view</a><a class="chip" href="?metric=likes">likes</a><a class="chip" href="?metric=comments">comments</a><a class="chip" href="?metric=shares">shares</a><a class="chip" href="?metric=saves">saves</a><a class="chip" href="?metric=profile_visits_attributed">profile visits attributed</a><a class="chip" href="?metric=follows_attributed">follows attributed</a><a class="chip" href="?metric=completion_percent">completion percent</a><a class="chip" href="?metric=comments_per_view">comments per view</a><a class="chip" href="?metric=likes_per_view">likes per view</a><a class="chip" href="?metric=saves_per_view">saves per view</a><a class="chip" href="?metric=shares_per_view">shares per view</a><a class="chip" href="?metric=profile_visits_per_view">profile visits per view</a></div>`,
		`<tr><th>Piece</th><th>Platform</th><th>Job</th><th>views</th><th>follows per view</th><th>likes</th><th>comments</th><th>shares</th><th>saves</th><th>profile visits attributed</th><th>follows attributed</th><th>completion percent</th><th>comments per view</th><th>likes per view</th><th>saves per view</th><th>shares per view</th><th>profile visits per view</th></tr>`,
		`<tr><td><a href="/pieces/t05-R1" data-drawer>t05-R1</a></td><td>TikTok</td><td>growth</td>
<td class="n"><span class="mx x-b3">2.3×</span><div class="faint">6,000</div></td><td class="n"><span class="mx x-0">1.0×</span><div class="faint">1%</div></td>`,
		`<div class="h2">This Batch against the one before · views</div>`,
	)
	if n := strings.Count(step1, `<tr><td><a href="/pieces/`); n != 7 {
		t.Errorf("the evidence table has %d Posts, want 7", n)
	}
	medians := step1[strings.Index(step1, "This Batch against the one before"):]
	if n := strings.Count(medians[:strings.Index(medians, "</table>")], "<tr><td>"); n != 2 {
		t.Errorf("the medians table has %d rows, want the 2 views medians", n)
	}
	shows(t, data, dec5, "/batches/t05/check-ins/7d?metric=completion_percent",
		`Benchmark for videos 30 seconds or shorter: 40-50%`,
		`Benchmark for videos around 2 minutes: about 5%`,
		`<td class="n">19% <span class="faint">(6)</span></td>`,
	)
	shows(t, data, dec5, "/batches/t05/check-ins/7d/labels",
		`<title>t05 · 7d · which Labels keep working? · decision page</title>`,
		`<div><span>Posts read</span>0 of 7, 7 partly</div><div><span>Opened</span>Dec 2</div><div><span>Status</span>due</div>`,
		`<div class="chips"><a class="chip on" href="?metric=views">views</a><a class="chip" href="?metric=comments">comments</a><a class="chip" href="?metric=follows_attributed">follows attributed</a><a class="chip" href="?metric=follows_per_view">follows per view</a><a class="chip" href="?metric=comments_per_view">comments per view</a></div>`,
	)
	shows(t, data, dec5, "/batches/t08/check-ins/7d",
		`<div><span>Posts read</span>0 of 2</div><div><span>Opened</span>—</div><div><span>Status</span>no publish time</div>`,
		`No Post in this Batch has a read at 7d yet.`,
	)
	shows(t, data, dec5, "/batches/t08/check-ins/7d/labels", `This read is not due yet, so it takes no Call.`)
	shows(t, data, dec5, "/pieces/t05-R1",
		`<title>Piece R1 · decision page</title>`,
		`<p class="pills"><span class="pill">job: growth</span> <span class="pill">topic: containers-kubernetes-linux</span> <span class="pill">format: this-vs-that</span> <span class="pill">look: talking-head</span> <span class="pill">opening: as-is</span> <span class="pill">call to action: curiosity</span> <span class="pill">cta delivery: spoken</span> </p>`,
		`<p class="note">Job growth leads.`,
		`<td><div class="faint">upcoming</div><div class="mrow lead"><span>views <span class="faint">—</span></span><span class="nr"><i class="ring"></i>not yet read</span></div><div class="mrow lead"><span>follows per view <span class="faint">—</span></span><span class="nr"><i class="ring"></i>not yet read</span></div></td>`,
		`<div class="mrow"><span>likes <span class="faint">300</span></span>`,
	)
	for _, path := range []string{"/batches/nope/check-ins/7d", "/batches/nope/check-ins/7d/labels", "/posts/nope/packaging/7d"} {
		if code, body := render(t, data, dec5, path); code != http.StatusNotFound || !strings.Contains(body, "not found") {
			t.Errorf("%s: %d, want 404\n%s", path, code, body)
		}
	}
}

func TestPageOlderBatch(t *testing.T) {
	data := servedData(t)
	mar28 := time.Date(2026, 3, 28, 9, 0, 0, 0, content.Pacific)
	shows(t, data, mar28, "/batches/t01/check-ins/7d",
		`<div class="chips"><a class="chip on" href="?metric=views">views</a><a class="chip" href="?metric=likes">likes</a><a class="chip" href="?metric=follows_per_view">follows per view</a><a class="chip" href="?metric=comments">comments</a>`,
	)
	shows(t, data, mar28, "/batches/t01/check-ins/7d/labels?step1="+strings.Repeat("a", 64),
		`<select id="moved_by" name="moved_by"><option value="">none</option><option value="views">views</option><option value="likes">likes</option><option value="follows_per_view">follows per view</option><option value="comments">comments</option><option value="shares">shares</option><option value="saves">saves</option><option value="follows_attributed">follows attributed</option><option value="average_watch_seconds">average watch seconds</option><option value="completion_percent">completion percent</option><option value="comments_per_view">comments per view</option><option value="likes_per_view">likes per view</option><option value="saves_per_view">saves per view</option><option value="shares_per_view">shares per view</option></select>`,
	)
	shows(t, data, mar28, "/pieces/t01-A1/drawer", `<span class="pill">tactic: Name the error message before showing the fix</span>`)
	shows(t, data, mar28, "/posts/t03-Q1-youtube/packaging/7d",
		`<title>Packaging read · t03-Q1-youtube · 7d · decision page</title>`,
		`<div class="status"><div><span>Read</span>packaging · 7d</div><div><span>Post</span>t03-Q1-youtube</div><div><span>Status</span>not built yet</div></div>`,
	)
}

func TestServeAnswersThePage(t *testing.T) {
	data := servedData(t)
	r, w := io.Pipe()
	done := make(chan error, 1)
	go func() {
		fs := flag.NewFlagSet("serve", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		done <- serve(fs, &data, []string{"--port", "0"}, &printer{w: w}, time.Now)
	}()
	said := make(chan string, 1)
	go func() {
		line, _ := bufio.NewReader(r).ReadString('\n')
		said <- line
	}()
	var line string
	select {
	case line = <-said:
	case err := <-done:
		t.Fatalf("serve stopped before saying where it serves: %v", err)
	case <-time.After(30 * time.Second):
		t.Fatal("serve said nothing for 30 seconds")
	}
	addr := regexp.MustCompile(`^serving .+store\.sqlite at http://(127\.0\.0\.1:\d+)/ \(JSON under /api\); only a Call writes; Ctrl-C stops it\n$`).FindStringSubmatch(line)
	if addr == nil {
		t.Fatalf("serve says %q", line)
	}
	res, err := http.Get("http://" + addr[1] + "/")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK || !strings.Contains(string(body), `<title>Home · decision page</title>`) {
		t.Errorf("GET /: %d\n%s", res.StatusCode, body)
	}
	if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Errorf("serve after Ctrl-C: %v", err)
	}
}

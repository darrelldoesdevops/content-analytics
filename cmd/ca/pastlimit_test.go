package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/page"
)

func reads(t *testing.T, home map[string]any, key string) string {
	t.Helper()
	var out []string
	for _, d := range list(t, home, key) {
		m := d.(map[string]any)
		out = append(out, fmt.Sprint(m["batch"], " ", m["check_in"], " ", m["due_at"], " ", m["route"]))
	}
	return strings.Join(out, "\n")
}

func TestPastLimitCheckInsAreNotDue(t *testing.T) {
	data := batchData(t, t.TempDir())
	s := served{t, data}

	t.Run("home lists a Check-in with a read as due and one no read can reach as past limit", func(t *testing.T) {
		home := s.ok(dec5, "/api/home")
		for key, wantReads := range map[string]string{
			"due_now": "t02 7d 2026-03-19T18:00:00-07:00 /api/batches/t02/check-ins/7d\n" +
				"t03 7d 2026-03-29T17:00:00-07:00 /api/batches/t03/check-ins/7d\n" +
				"t05 7d 2026-12-02T19:00:00-08:00 /api/batches/t05/check-ins/7d",
			"past_limit": "t02 28d 2026-04-09T18:00:00-07:00 /api/batches/t02/check-ins/28d\n" +
				"t03 28d 2026-04-19T17:00:00-07:00 /api/batches/t03/check-ins/28d",
			"upcoming": "t05 28d 2026-12-23T19:00:00-08:00 /api/batches/t05/check-ins/28d",
		} {
			if got := reads(t, home, key); got != wantReads {
				t.Errorf("%s:\n%s\nwant:\n%s", key, got, wantReads)
			}
		}
		shows(t, data, dec5, "/",
			`<h1>3 reads due</h1>`,
			`<div class="h2">Past limit</div>
<table class="tbl"><tr class="past"><td><a href="/batches/t02/check-ins/28d">Batch t02</a></td><td>28d</td><td>no Post read in time · due Apr 9</td></tr><tr class="past"><td><a href="/batches/t03/check-ins/28d">Batch t03</a></td><td>28d</td><td>no Post read in time · due Apr 19</td></tr></table>`,
			`<a class="ev past" href="/batches/t02/check-ins/28d"><span>Apr 9</span><b>t02 · 28d</b></a>`,
			`<a class="ev past" href="/batches/t03/check-ins/28d"><span>Apr 19</span><b>t03 · 28d</b></a>`,
		)
	})

	t.Run("a past-limit screen opens, says why it has no reads and offers no Call", func(t *testing.T) {
		shows(t, data, dec5, "/batches/t02/check-ins/28d",
			`<div><span>Posts read</span>0 of 40</div><div><span>Opened</span>Apr 9</div><div><span>Status</span>past limit</div>`,
			`<a class="ev past now" href="/batches/t02/check-ins/28d">`,
			`<p class="nr">Past limit: no Post in this Batch was read in time for 28d, and a later read cannot count.</p>`,
		)
		labels := shows(t, data, dec5, "/batches/t02/check-ins/28d/labels?step1="+strings.Repeat("a", 64),
			`<div><span>Status</span>past limit</div>`,
			`<a class="ev past now" href="/batches/t02/check-ins/28d">`,
			`<p class="nr">No Post in this Batch was read in time for 28d, so it takes no Call.</p>`,
		)
		if strings.Contains(labels, "<form") || strings.Contains(labels, "not due yet") {
			t.Error("a past-limit read offers a Call form or says it is not due yet")
		}
	})

	t.Run("a Batch with some reads stays due", func(t *testing.T) {
		body := shows(t, data, dec5, "/batches/t03/check-ins/7d", `<div><span>Status</span>due</div>`)
		if strings.Contains(body, "Past limit:") {
			t.Error("t03 7d has reads but says past limit")
		}
	})

	t.Run("a past-limit read takes no Call", func(t *testing.T) {
		h, _ := callServer(t, data, dec5)
		d := digests(t, h, "/api/batches/t02/check-ins/28d")
		code, body := postCall(t, h, "/api/batches/t02/check-ins/28d/calls", "application/json", callBody(`"worked": "x"`, d))
		if code != http.StatusConflict || body["error"] != "the 28d read of t02 is past limit: no Post was read in time, so it takes no Call" {
			t.Errorf("%d %v, want 409 saying it is past limit", code, body)
		}
		if n := callCount(t, data); n != 0 {
			t.Fatalf("a past-limit Call was saved: %d", n)
		}
	})

	t.Run("a Check-in whose Spans are open but unread waits as upcoming", func(t *testing.T) {
		dec24 := time.Date(2026, 12, 24, 9, 0, 0, 0, content.Pacific)
		home := s.ok(dec24, "/api/home")
		if got := reads(t, home, "upcoming"); got != "t05 28d 2026-12-23T19:00:00-08:00 /api/batches/t05/check-ins/28d" {
			t.Errorf("upcoming:\n%s", got)
		}
		if got := reads(t, home, "due_now") + reads(t, home, "past_limit"); strings.Contains(got, "t05 28d") {
			t.Errorf("t05 28d is due or past limit with its Spans open and nothing read:\n%s", got)
		}
		shows(t, data, dec24, "/batches/t05/check-ins/28d",
			`<div><span>Posts read</span>0 of 7</div><div><span>Opened</span>Dec 23</div><div><span>Status</span>upcoming</div>`,
			`<a class="ev upcoming now" href="/batches/t05/check-ins/28d">`,
		)
		labels := shows(t, data, dec24, "/batches/t05/check-ins/28d/labels?step1="+strings.Repeat("a", 64),
			`<div><span>Status</span>upcoming</div>`,
			`<p class="nr">This read is not due yet, so it takes no Call.</p>`,
		)
		if strings.Contains(labels, "<form") {
			t.Error("a Check-in Home lists as upcoming offers a Call form")
		}
		before, err := os.ReadFile(filepath.Join(data, "store.sql"))
		if err != nil {
			t.Fatal(err)
		}
		h, _ := callServer(t, data, dec24)
		d := digests(t, h, "/api/batches/t05/check-ins/28d")
		code, body := postCall(t, h, "/api/batches/t05/check-ins/28d/calls", "application/json", callBody(`"worked": "x"`, d))
		if code != http.StatusConflict || body["error"] != "the 28d read of t05 is not due yet, so it takes no Call" {
			t.Errorf("%d %v, want 409 saying it is not due yet", code, body)
		}
		after, err := os.ReadFile(filepath.Join(data, "store.sql"))
		if err != nil {
			t.Fatal(err)
		}
		if n := callCount(t, data); n != 0 || string(after) != string(before) {
			t.Fatalf("a refused Call wrote: %d Calls, store.sql changed %v", n, string(after) != string(before))
		}
	})

	t.Run("a date in another year shows its year", func(t *testing.T) {
		jan10 := time.Date(2027, 1, 10, 9, 0, 0, 0, content.Pacific)
		shows(t, data, jan10, "/",
			`<a class="ev past" href="/batches/t05/check-ins/28d"><span>Dec 23, 2026</span><b>t05 · 28d</b></a>`,
			`<td>28d</td><td>no Post read in time · due Dec 23, 2026</td>`,
			`<td class="mute">due Dec 2, 2026</td>`,
			`<div><span>As of</span>Jan 10</div>`,
		)
		shows(t, data, jan10, "/batches/t05/check-ins/7d", `<div><span>Opened</span>Dec 2, 2026</div>`)
		shows(t, data, jan10, "/pieces/t05-R1/drawer", `<div class="faint">Nov 23, 2026</div>`)
	})
}

func TestAPostWithNoNumbersShowsWhy(t *testing.T) {
	data := batchData(t, t.TempDir())
	body := shows(t, data, dec5, "/batches/t03/check-ins/7d",
		`<text x="0" y="102.0" class="who"><tspan class="plat">TikTok</tspan> t03-Q3</text>
<circle class="ring" cx="565.0" cy="98.0" r="6"/><text class="nrt" x="578.0" y="102.0">past limit</text>`,
	)
	q3 := body[strings.Index(body, `<td><a href="/pieces/t03-Q3" data-drawer>`):]
	q3 = q3[:strings.Index(q3, "</tr>")]
	if n := strings.Count(q3, `<td class="n"><span class="nr"><i class="ring"></i>past limit</span></td>`); n != 7 || strings.Contains(q3, "—") {
		t.Errorf("t03-Q3's evidence row shows past limit in %d of 7 cells:\n%s", n, q3)
	}
	q1 := body[strings.Index(body, `<td><a href="/pieces/t03-Q1" data-drawer>t03-Q1</a></td><td>YouTube</td>`):]
	if q1 = q1[:strings.Index(q1, "</tr>")]; strings.Contains(q1, "past limit") || !strings.Contains(q1, `<span class="faint">—</span>`) {
		t.Errorf("a partly read Post's metric it has no number for shows a reason:\n%s", q1)
	}
	shows(t, data, dec5, "/batches/t02/check-ins/28d", `<text class="nrt" x="578.0" y="18.0">past limit</text>`)
	shows(t, data, dec5, "/pieces/t03-Q3/drawer", `<td><div class="faint">past limit</div><div class="mrow lead"><span>views <span class="faint">—</span></span><span class="nr"><i class="ring"></i>past limit</span></div></td>`)
}

func TestPastLimitListsOldestFirst(t *testing.T) {
	data := batchData(t, t.TempDir())
	mustCa(t, time.Date(2026, 4, 20, 9, 0, 0, 0, content.Pacific), "import-sheet", "../../testdata/t01-sheet.csv", "--batch", "z01", "--data", data)
	home := served{t, data}.ok(time.Date(2027, 1, 10, 9, 0, 0, 0, content.Pacific), "/api/home")
	var got []string
	for _, d := range list(t, home, "past_limit") {
		m := d.(map[string]any)
		got = append(got, fmt.Sprint(m["batch"], " ", m["check_in"]))
	}
	if want := "z01 28d, t02 28d, t03 28d, t05 28d"; strings.Join(got, ", ") != want {
		t.Errorf("past limit %v, want %s", got, want)
	}
}

func TestCallTooLargeSaysSoPlainly(t *testing.T) {
	data := batchData(t, t.TempDir())
	h, _ := callServer(t, data, dec5)
	d := digests(t, h, "/api/batches/t05/check-ins/7d")
	code, body := postCall(t, h, "/api/batches/t05/check-ins/7d/calls", "application/json", callBody(`"worked": "`+strings.Repeat("a", 64<<10)+`"`, d))
	if code != http.StatusBadRequest || body["error"] != "a Call is too large: keep it under 64 KB of text" {
		t.Errorf("%d %v, want 400 saying the Call is too large", code, body)
	}
}

func TestAssetsServeOnlyTheAssetFiles(t *testing.T) {
	data := servedData(t)
	h := page.Handler(data, time.Now)
	for _, path := range []string{"/assets/%2e%2e/templates/labels.html", "/assets/%2e%2e", "/assets/", "/assets/nope.css", "/assets/..%2ftemplates%2flabels.html"} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Host = "127.0.0.1:8047"
		h.ServeHTTP(rec, req)
		if body := rec.Body.String(); rec.Code == http.StatusOK || strings.Contains(body, "{{") || strings.Contains(body, "<pre>") {
			t.Errorf("%s: %d\n%s", path, rec.Code, body)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/assets/page.css", nil)
	req.Host = "127.0.0.1:8047"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), ".ev.past b") {
		t.Errorf("/assets/page.css: %d", rec.Code)
	}
}

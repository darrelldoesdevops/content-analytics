package page

import (
	"database/sql"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func float(f float64) *float64 { return &f }

func TestToneDarkensAwayFromOne(t *testing.T) {
	for x, want := range map[float64]string{8: "x-b4", 4: "x-b4", 2: "x-b2", 1.5: "x-b2", 1.2: "x-b1", 1.117: "x-b1", 1.1: "x-0", 1.05: "x-0", 1: "x-0", 0.95: "x-0", 0.9: "x-0", 0.895: "x-y1", 0.8: "x-y1", 0.5: "x-y2", 0.3: "x-y4", 0: "x-y4"} {
		if got := tone(&x); got != want {
			t.Errorf("tone(%v) = %s, want %s", x, got, want)
		}
	}
	if got := tone(nil); got != "x-none" {
		t.Errorf("tone(nil) = %s, want x-none", got)
	}
}

func TestFormats(t *testing.T) {
	v := float
	yes, no := true, false
	late := funcs["late"].(func(*bool) bool)
	for _, c := range [][2]any{
		{fmtMultiple(v(2.26)), "2.3×"},
		{fmtMultiple(v(12.4)), "12×"},
		{fmtMultiple(v(10)), "10×"},
		{fmtMultiple(v(0.1)), "0.1×"},
		{fmtMultiple(v(0.04)), "0.04×"},
		{fmtMultiple(v(0.01)), "0.01×"},
		{fmtMultiple(v(0.004)), "<0.01×"},
		{fmtMultiple(v(0)), "0.00×"},
		{fmtMultiple(nil), ""},
		{count(1000), "1,000"},
		{count(100), "100"},
		{count(v(1234567)), "1,234,567"},
		{count(v(2.5)), "2.5"},
		{count((*float64)(nil)), "—"},
		{count("x"), "—"},
		{fmtValue(-1234.0, content.UnitCount), "-1,234"},
		{fmtValue(0.0, content.UnitCount), "0"},
		{fmtValue(22.5, content.UnitPercent), "22.5%"},
		{fmtValue(40.0, content.UnitPercent), "40%"},
		{fmtValue(0.125, content.UnitProportion), "12.5%"},
		{fmtValue(7.5, content.UnitSeconds), "8s"},
		{fmtValue(2.0, content.UnitTimes), "2"},
		{fmtValue(v(0.666), content.UnitTimes), "0.67"},
		{fmtValue(100.0, content.UnitTimes), "100"},
		{oneDecimal(2.5), "2.5"},
		{oneDecimal(v(38)), "38.0"},
		{oneDecimal((*float64)(nil)), ""},
		{oneDecimal(3), ""},
		{fmtDay(nil), "—"},
		{fmtDay(new("2026-12-06T02:00:00Z")), "Dec 5"},
		{fmtDay(new("soon")), "soon"},
		{platformName("youtube"), "YouTube"},
		{platformName("tiktok"), "TikTok"},
		{platformName("instagram"), "Instagram"},
		{platformName("blog"), "blog"},
		{metricName("follows_per_view"), "follows per view"},
		{pageRoute("/api/pieces/t05-R1"), "/pieces/t05-R1"},
		{late(nil), false},
		{late(&no), false},
		{late(&yes), true},
	} {
		if c[0] != c[1] {
			t.Errorf("got %q, want %q", c[0], c[1])
		}
	}
}

func TestRailFollowsTheQuestions(t *testing.T) {
	h := homeScreen{
		AsOf: new("2026-12-05T17:00:00Z"),
		DueNow: []dueRead{
			{Read: "batch", Batch: "t05", CheckIn: "7d", Route: "/api/batches/t05/check-ins/7d"},
			{Read: "packaging", Post: "t05-R1-youtube", CheckIn: "7d", Route: "/api/posts/t05-R1-youtube/packaging/7d"},
		},
		Upcoming: []dueRead{{Read: "batch", Batch: "t05", CheckIn: "28d", Route: "/api/batches/t05/check-ins/28d"}},
	}
	rail := func(states ...string) []stop {
		out := []stop{
			{When: h.AsOf, Label: "Home", Href: "/"},
			{Label: "t05 · 7d · Posts", Href: "/batches/t05/check-ins/7d"},
			{Label: "t05 · 7d · Labels", Href: "/batches/t05/check-ins/7d/labels"},
			{Label: "Packaging · t05-R1-youtube · 7d", Href: "/posts/t05-R1-youtube/packaging/7d"},
			{Label: "t05 · 28d", Href: "/batches/t05/check-ins/28d"},
		}
		for i := range out {
			out[i].State = states[i]
		}
		return out
	}
	for path, want := range map[string]struct {
		rail []stop
		nav  *nav
	}{
		"/":                                  {rail("now", "", "", "", "upcoming"), &nav{Pos: 1, Of: 4, Next: "/batches/t05/check-ins/7d"}},
		"/batches/t05/check-ins/7d/labels":   {rail("done", "done", "now", "", "upcoming"), &nav{Pos: 3, Of: 4, Back: "/batches/t05/check-ins/7d", Next: "/posts/t05-R1-youtube/packaging/7d"}},
		"/posts/t05-R1-youtube/packaging/7d": {rail("done", "done", "done", "now", "upcoming"), &nav{Pos: 4, Of: 4, Back: "/batches/t05/check-ins/7d/labels"}},
		"/batches/t05/check-ins/28d":         {rail("", "", "", "", "upcoming now"), nil},
		"/batches/t05/check-ins/28d/labels":  {rail("", "", "", "", "upcoming now"), nil},
		"/pieces/t05-R1":                     {rail("", "", "", "", "upcoming"), nil},
	} {
		f := framed(h, path)
		if !reflect.DeepEqual(f.Rail, want.rail) {
			t.Errorf("%s: rail\n%+v\nwant\n%+v", path, f.Rail, want.rail)
		}
		if !reflect.DeepEqual(f.Nav, want.nav) {
			t.Errorf("%s: nav %+v, want %+v", path, f.Nav, want.nav)
		}
		if f.AsOf != h.AsOf || !reflect.DeepEqual(f.home, h) {
			t.Errorf("%s: the frame does not carry the home screen", path)
		}
	}
}

func TestReadStatus(t *testing.T) {
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, content.Pacific)
	for _, c := range []struct {
		due   *string
		posts []string
		want  []fact
	}{
		{new("2026-12-03T03:00:00Z"), []string{"read", "partial", "not yet read", "read"}, []fact{{"Posts read", "2 of 4, 1 partly"}, {"Opened", "Dec 2"}, {"Status", "due"}}},
		{new("2026-12-24T03:00:00Z"), []string{"read"}, []fact{{"Posts read", "1 of 1"}, {"Opened", "Dec 23"}, {"Status", "upcoming"}}},
		{new("soon"), nil, []fact{{"Posts read", "0 of 0"}, {"Opened", "soon"}, {"Status", "due"}}},
		{nil, []string{"no publish time"}, []fact{{"Posts read", "0 of 1"}, {"Opened", "—"}, {"Status", "no publish time"}}},
	} {
		var f frame
		readStatus(&f, "t05", "7d", c.due, c.posts, now)
		if want := append([]fact{{"Batch", "t05"}, {"Check-in", "7d"}}, c.want...); !reflect.DeepEqual(f.Status, want) {
			t.Errorf("readStatus(%v) = %v, want %v", c.posts, f.Status, want)
		}
	}
}

func TestPickAndChips(t *testing.T) {
	ask := func(q string) *http.Request { return httptest.NewRequest(http.MethodGet, "/?"+q, nil) }
	for _, c := range []struct {
		q       string
		metrics []string
		want    string
	}{
		{"metric=likes", []string{"views", "likes"}, "likes"},
		{"metric=shares", []string{"views", "likes"}, "views"},
		{"", []string{"likes", "views"}, "views"},
		{"", []string{"likes", "saves"}, "likes"},
		{"", nil, "views"},
	} {
		if got := pick(ask(c.q), c.metrics); got != c.want {
			t.Errorf("pick(%q, %v) = %s, want %s", c.q, c.metrics, got, c.want)
		}
	}
	got := chips([]string{"views", "likes"}, "likes", url.Values{"step1": {"abc"}})
	want := []chip{{Name: "views", Href: "?metric=views&step1=abc"}, {Name: "likes", Href: "?metric=likes&step1=abc", On: true}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("chips = %+v, want %+v", got, want)
	}
	if !digestShape.MatchString(strings.Repeat("0a", 32)) || digestShape.MatchString(strings.Repeat("0A", 32)) || digestShape.MatchString(strings.Repeat("0a", 33)) {
		t.Error("digestShape does not match exactly 64 lower-case hex digits")
	}
}

func TestStripPlotPlacesEachPost(t *testing.T) {
	yes := true
	post := func(piece string, n *shownNumber) batchPost {
		p := batchPost{Piece: piece, Platform: "tiktok", Route: "/api/pieces/" + piece}
		if n != nil {
			n.Metric = "views"
			p.Numbers = []shownNumber{{number: number{Metric: "likes", Multiple: float(9)}}, *n}
		}
		return p
	}
	t.Run("ticks reach the ends of the range", func(t *testing.T) {
		pl := strip([]batchPost{post("a", &shownNumber{number: number{Multiple: float(0.1625)}}), post("b", &shownNumber{number: number{Multiple: float(8 / 1.3)}})}, "views")
		var labels []string
		for _, tk := range pl.Ticks {
			labels = append(labels, tk.Label)
			if tk.One != (tk.Label == "1×") || (tk.One && tk.X != pl.One) {
				t.Errorf("tick %+v: only 1× is the Baseline line, at %v", tk, pl.One)
			}
		}
		if want := []string{"0.125×", "0.25×", "0.5×", "1×", "2×", "4×", "8×"}; !reflect.DeepEqual(labels, want) {
			t.Errorf("ticks %v, want %v", labels, want)
		}
		if first, last := pl.Ticks[0].X, pl.Ticks[len(pl.Ticks)-1].X; math.Abs(first-300) > 1e-9 || math.Abs(last-830) > 1e-9 {
			t.Errorf("the range ends at %v and %v, want 300 and 830", first, last)
		}
	})
	t.Run("a narrow range keeps only its own ticks", func(t *testing.T) {
		var labels []string
		for _, tk := range strip([]batchPost{post("a", &shownNumber{number: number{Multiple: float(1)}})}, "views").Ticks {
			labels = append(labels, tk.Label)
		}
		if want := []string{"0.25×", "0.5×", "1×", "2×", "4×"}; !reflect.DeepEqual(labels, want) {
			t.Errorf("ticks %v, want %v", labels, want)
		}
	})
	pl := strip([]batchPost{
		post("above", &shownNumber{number: number{Multiple: float(2), Late: &yes}}),
		post("zero", &shownNumber{number: number{Multiple: float(0)}}),
		post("unread", &shownNumber{number: number{ValueMissing: content.MissingNotYetRead}}),
		post("nobase", &shownNumber{number: number{Value: float(10), MultipleMissing: content.MissingNoBaseline, Late: &yes}}),
		post("none", nil),
	}, "views")
	lo, hi := 1.0/64/1.3, 4*1.3
	at := func(x float64) float64 { return 300 + (math.Log(x)-math.Log(lo))/(math.Log(hi)-math.Log(lo))*530 }
	near := func(a, b float64) bool { return math.Abs(a-b) < 1e-9 }
	if pl.Width != 900 || pl.Left != 300 || pl.Axis != 140 || pl.Height != 164 || pl.LabelY != 156 || !near(pl.One, at(1)) {
		t.Errorf("plot %+v, want width 900, left 300, axis 140, height 164, label at 156, 1× at %v", pl, at(1))
	}
	want := []plotRow{
		{Y: 14, TextY: 18, X: at(2), Piece: "above", Text: "2.0×", Tone: "x-b2", Late: true, Multiple: true},
		{Y: 42, TextY: 46, X: at(1.0 / 64), Piece: "zero", Text: "0.00×", Tone: "x-y4", Multiple: true},
		{Y: 70, TextY: 74, X: at(1), Piece: "unread", Text: "not yet read", Tone: "x-none"},
		{Y: 98, TextY: 102, X: at(1), Piece: "nobase", Text: "no baseline yet", Tone: "x-none", Late: true},
		{Y: 126, TextY: 130, X: at(1), Piece: "none", Text: "—", Tone: "x-none"},
	}
	if len(pl.Rows) != len(want) {
		t.Fatalf("%d rows, want %d", len(pl.Rows), len(want))
	}
	for i, w := range want {
		got := pl.Rows[i]
		w.Platform, w.Href, w.TextX = "TikTok", "/pieces/"+w.Piece, w.X+13
		if !near(got.X, w.X) || !near(got.TextX, w.TextX) {
			t.Errorf("row %s at x %v, text %v; want %v, %v", w.Piece, got.X, got.TextX, w.X, w.TextX)
		}
		got.X, got.TextX, w.X, w.TextX = 0, 0, 0, 0
		if got != w {
			t.Errorf("row %+v, want %+v", got, w)
		}
	}
}

func serveOne(t *testing.T, dataDir string, build builder) (int, http.Header, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	now := func() time.Time { return time.Date(2026, 12, 5, 9, 0, 0, 0, content.Pacific) }
	view(dataDir, now, "home", "layout", build).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	return rec.Code, rec.Header(), rec.Body.String()
}

func emptyStore(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	db, err := store.OpenRecord(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestViewAnswersProblemsPlainly(t *testing.T) {
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, store.File), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	if err := os.Mkdir(filepath.Join(folder, store.File), 0o700); err != nil {
		t.Fatal(err)
	}
	shown := func(*sql.Tx, *http.Request, time.Time, frame) (any, error) {
		return problemView{frame: frame{Title: "Shown"}, Error: "built"}, nil
	}
	for _, c := range []struct {
		name  string
		dir   string
		build builder
		code  int
		says  string
	}{
		{"no store", t.TempDir(), shown, http.StatusServiceUnavailable, "run ca restore"},
		{"a folder where the store goes", folder, shown, http.StatusServiceUnavailable, ""},
		{"a store with no tables", broken, shown, http.StatusInternalServerError, "no such table"},
		{"a builder that fails", emptyStore(t), func(*sql.Tx, *http.Request, time.Time, frame) (any, error) { return nil, errors.New("the read broke") }, http.StatusInternalServerError, "the read broke"},
		{"nothing there", emptyStore(t), func(*sql.Tx, *http.Request, time.Time, frame) (any, error) { return nil, errNotFound }, http.StatusNotFound, "not found"},
		{"a view the template cannot show", emptyStore(t), shown, http.StatusInternalServerError, "can&#39;t evaluate field Home"},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, h, body := serveOne(t, c.dir, c.build)
			if code != c.code || !strings.Contains(body, "<h1>Not shown</h1>") || !strings.Contains(body, c.says) {
				t.Errorf("%d, want %d saying %q:\n%s", code, c.code, c.says, body)
			}
			if n := strings.Count(body, "<!doctype html>"); n != 1 {
				t.Errorf("%d pages in one answer", n)
			}
			for k, v := range map[string]string{"Content-Type": "text/html; charset=utf-8", "Content-Security-Policy": policy, "X-Content-Type-Options": "nosniff"} {
				if h.Get(k) != v {
					t.Errorf("%s: %q, want %q", k, h.Get(k), v)
				}
			}
		})
	}
}

func TestHomeWithNothingYet(t *testing.T) {
	code, _, body := serveOne(t, emptyStore(t), homePage)
	if code != http.StatusOK {
		t.Fatalf("%d\n%s", code, body)
	}
	for _, w := range []string{
		`<title>Home · decision page</title>`,
		`<div class="status"><div><span>Status</span>nothing due</div><div><span>As of</span>Dec 5</div></div>`,
	} {
		if !strings.Contains(body, w) {
			t.Errorf("home does not show %q:\n%s", w, body)
		}
	}
	if strings.Contains(body, "Start with the first question") {
		t.Error("home offers a first question with nothing due")
	}
}

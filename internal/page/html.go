package page

import (
	"bytes"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"html/template"
	"math"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

//go:embed assets templates
var files embed.FS

const policy = "default-src 'none'; style-src 'self'; script-src 'self'; img-src 'self' data:; connect-src 'self'; form-action 'self'; base-uri 'none'; frame-ancestors 'none'"

var funcs = template.FuncMap{
	"x":        fmtMultiple,
	"tone":     tone,
	"value":    fmtValue,
	"metric":   metricName,
	"day":      fmtDay,
	"platform": platformName,
	"page":     pageRoute,
	"n":        oneDecimal,
	"count":    count,
	"late":     func(b *bool) bool { return b != nil && *b },
	"lateMark": func(h *float64) string { return content.LateMark(*h) },
}

var layouts = map[string]*template.Template{}

func init() {
	for _, name := range []string{"home", "posts", "labels", "piece", "packaging", "problem"} {
		layouts[name] = template.Must(template.New(name).Funcs(funcs).ParseFS(files, "templates/layout.html", "templates/drawer.html", "templates/"+name+".html"))
	}
}

func pages(mux *http.ServeMux, dataDir string, now func() time.Time) {
	mux.HandleFunc("GET /assets/{name}", asset)
	mux.Handle("GET /{$}", view(dataDir, now, "home", "layout", homePage))
	mux.Handle("GET /batches/{batch}/check-ins/{check_in}", view(dataDir, now, "posts", "layout", postsPage))
	mux.Handle("GET /batches/{batch}/check-ins/{check_in}/labels", view(dataDir, now, "labels", "layout", labelsPage))
	mux.Handle("GET /pieces/{piece}", view(dataDir, now, "piece", "layout", piecePage))
	mux.Handle("GET /pieces/{piece}/drawer", view(dataDir, now, "piece", "drawer", piecePage))
	mux.Handle("GET /posts/{post}/packaging/{check_in}", view(dataDir, now, "packaging", "layout", packagingPage))
}

func asset(w http.ResponseWriter, r *http.Request) {
	name := r.PathValue("name")
	b, err := files.ReadFile("assets/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(b))
}

type builder func(tx *sql.Tx, r *http.Request, now time.Time, f frame) (any, error)

func view(dataDir string, now func() time.Time, set, name string, build builder) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		at := now()
		var out bytes.Buffer
		code, err := within(dataDir, r, func(tx *sql.Tx) error {
			h, err := home(tx, at)
			if err != nil {
				return err
			}
			f := framed(h, r.URL.EscapedPath())
			v, err := build(tx, r, at, f)
			if err != nil {
				return err
			}
			return layouts[set].ExecuteTemplate(&out, name, v)
		})
		if err != nil {
			out.Reset()
			if errors.Is(err, errNotFound) {
				code = http.StatusNotFound
			}
			_ = layouts["problem"].ExecuteTemplate(&out, "layout", problemView{frame: frame{Title: "Not shown"}, Error: err.Error()})
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.WriteHeader(code)
		_, _ = out.WriteTo(w)
	})
}

func within(dataDir string, r *http.Request, read func(*sql.Tx) error) (int, error) {
	db, err := store.Open(dataDir)
	if err != nil {
		return http.StatusServiceUnavailable, err
	}
	defer func() { _ = db.Close() }()
	tx, err := db.BeginTx(r.Context(), nil)
	if err != nil {
		return http.StatusServiceUnavailable, err
	}
	defer func() { _ = tx.Rollback() }()
	if err := read(tx); err != nil {
		return http.StatusInternalServerError, err
	}
	return http.StatusOK, nil
}

type problemView struct {
	frame
	Error string
}

type frame struct {
	home   homeScreen
	Title  string
	AsOf   *string
	Rail   []stop
	Status []fact
	Nav    *nav
}

type stop struct {
	When  *string
	Label string
	Href  string
	State string
}

type fact struct {
	Name, Value string
}

type nav struct {
	Back, Next string
	Pos, Of    int
}

func questions(h homeScreen) []stop {
	s := []stop{{When: h.AsOf, Label: "Home", Href: "/"}}
	for _, d := range h.DueNow {
		r := pageRoute(d.Route)
		if d.Read == "batch" {
			s = append(s,
				stop{When: d.DueAt, Label: d.Batch + " · " + d.CheckIn + " · Posts", Href: r},
				stop{When: d.DueAt, Label: d.Batch + " · " + d.CheckIn + " · Labels", Href: r + "/labels"})
			continue
		}
		s = append(s, stop{When: d.DueAt, Label: "Packaging · " + d.Post + " · " + d.CheckIn, Href: r})
	}
	return s
}

func framed(h homeScreen, path string) frame {
	f := frame{home: h, AsOf: h.AsOf}
	steps := questions(h)
	at := -1
	for i, s := range steps {
		if s.Href == path {
			at = i
		}
	}
	for i := range steps {
		switch {
		case at < 0:
		case i < at:
			steps[i].State = "done"
		case i == at:
			steps[i].State = "now"
		}
	}
	f.Rail = steps
	for _, later := range []struct {
		reads []dueRead
		state string
	}{{h.Upcoming, "upcoming"}, {h.PastLimit, "past"}} {
		for _, u := range later.reads {
			s := stop{When: u.DueAt, Label: u.Batch + " · " + u.CheckIn, Href: pageRoute(u.Route), State: later.state}
			if s.Href == path || s.Href+"/labels" == path {
				s.State += " now"
			}
			f.Rail = append(f.Rail, s)
		}
	}
	if at >= 0 {
		f.Nav = &nav{Pos: at + 1, Of: len(steps)}
		if at > 0 {
			f.Nav.Back = steps[at-1].Href
		}
		if at+1 < len(steps) {
			f.Nav.Next = steps[at+1].Href
		}
	}
	return f
}

func oneDecimal(v any) string {
	switch f := v.(type) {
	case float64:
		return fixed(f, 1, 1)
	case *float64:
		if f != nil {
			return fixed(*f, 1, 1)
		}
	}
	return ""
}

func count(v any) string {
	if i, ok := v.(int); ok {
		v = float64(i)
	}
	return fmtValue(v, content.UnitCount)
}

func pageRoute(api string) string { return strings.TrimPrefix(api, "/api") }

func fmtMultiple(x *float64) string {
	switch {
	case x == nil:
		return ""
	case *x >= 10:
		return fixed(*x, 1, 0) + "×"
	case *x > 0 && *x < 0.01:
		return "<0.01×"
	case *x < 0.1:
		return fixed(*x, 1, 2) + "×"
	default:
		return fixed(*x, 1, 1) + "×"
	}
}

func fixed(v float64, times int64, places int) string {
	r, ok := new(big.Rat).SetString(strconv.FormatFloat(v, 'f', -1, 64))
	if !ok {
		return strconv.FormatFloat(v, 'f', places, 64)
	}
	return r.Mul(r, big.NewRat(times, 1)).FloatString(places)
}

func tone(x *float64) string {
	switch {
	case x == nil:
		return "x-none"
	case *x > 0.895 && *x < 1.117:
		return "x-0"
	}
	t := math.Max(-1, math.Min(1, math.Log2(*x)/2))
	level := int(math.Ceil(math.Abs(t) * 4))
	if math.Signbit(t) {
		return fmt.Sprintf("x-y%d", level)
	}
	return fmt.Sprintf("x-b%d", level)
}

func fmtValue(x any, u content.Unit) string {
	var v float64
	switch f := x.(type) {
	case float64:
		v = f
	case *float64:
		if f == nil {
			return "—"
		}
		v = *f
	default:
		return "—"
	}
	switch u {
	case content.UnitPercent:
		return trimZero(fixed(v, 1, 2)) + "%"
	case content.UnitProportion:
		return trimZero(fixed(v, 100, 1)) + "%"
	case content.UnitSeconds:
		return fixed(v, 1, 0) + "s"
	case content.UnitCount:
		if v == math.Trunc(v) {
			return thousands(int64(v))
		}
	}
	return trimZero(fixed(v, 1, 2))
}

func trimZero(s string) string {
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

func thousands(n int64) string {
	s := fmt.Sprint(n)
	if n < 0 {
		return "-" + thousands(-n)
	}
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

func metricName(m string) string { return strings.ReplaceAll(m, "_", " ") }

func platformName(p string) string {
	switch content.Platform(p) {
	case content.YouTube:
		return "YouTube"
	case content.TikTok:
		return "TikTok"
	case content.Instagram:
		return "Instagram"
	}
	return p
}

func fmtDay(asOf, s *string) string {
	if s == nil {
		return "—"
	}
	t, err := time.Parse(time.RFC3339, *s)
	if err != nil {
		return *s
	}
	t = t.In(content.Pacific)
	if asOf != nil {
		if now, _ := time.Parse(time.RFC3339, *asOf); now.In(content.Pacific).Year() == t.Year() {
			return t.Format("Jan 2")
		}
	}
	return t.Format("Jan 2, 2006")
}

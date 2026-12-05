package page

import (
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

type homeView struct {
	frame
	Home  homeScreen
	Start string
}

func homePage(_ *sql.Tx, _ *http.Request, _ time.Time, f frame) (any, error) {
	h := f.home
	v := homeView{frame: f, Home: h}
	v.Title = "Home"
	status := "nothing due"
	if n := len(h.DueNow); n > 0 {
		status = fmt.Sprintf("%d due", n)
		v.Start = f.Rail[1].Href
	}
	v.Status = []fact{{"Status", status}}
	if len(h.Upcoming) > 0 {
		u := h.Upcoming[0]
		v.Status = append(v.Status, fact{"Next", fmtDay(h.AsOf, u.DueAt) + " · " + u.Batch + " " + u.CheckIn})
	}
	if b := h.LatestBatch; b != nil {
		v.Status = append(v.Status, fact{"Latest Batch", fmt.Sprintf("%s · %d Pieces · %d Posts", b.Batch, b.Pieces, b.Posts)})
	}
	v.Status = append(v.Status, fact{"As of", fmtDay(h.AsOf, h.AsOf)})
	return v, nil
}

type chip struct {
	Name string
	Href string
	On   bool
}

type plotRow struct {
	Y, TextY float64
	X, TextX float64
	Platform string
	Piece    string
	Href     string
	Text     string
	Tone     string
	Late     bool
	Multiple bool
}

type tick struct {
	X     float64
	Label string
	One   bool
}

type plot struct {
	Width, Height, Axis, LabelY, Left, One float64
	Ticks                                  []tick
	Rows                                   []plotRow
}

type evidenceRow struct {
	Post    batchPost
	Cells   []*shownNumber
	Missing *content.MissingReason
}

func postMissing(status string) *content.MissingReason {
	var why content.MissingReason
	switch status {
	case content.MissingPastLimit.String():
		why = content.MissingPastLimit
	case content.MissingNoPublishTime.String():
		why = content.MissingNoPublishTime
	case string(content.DueNow), string(content.Upcoming):
		why = content.MissingNotYetRead
	default:
		return nil
	}
	return &why
}

type postsView struct {
	frame
	Read       batchScreen
	Metric     string
	Chips      []chip
	Plot       plot
	Columns    []string
	Evidence   []evidenceRow
	Medians    []batchMedian
	Benchmarks []benchmark
	Labels     string
	PastLimit  bool
}

func readStatus(f *frame, batch, checkIn string, due *string, posts []string, now time.Time) {
	read, partly := 0, 0
	for _, s := range posts {
		switch s {
		case "read":
			read++
		case "partial":
			partly++
		}
	}
	postsRead := fmt.Sprintf("%d of %d", read, len(posts))
	if partly > 0 {
		postsRead += fmt.Sprintf(", %d partly", partly)
	}
	status := content.MissingNoPublishTime.String()
	if due != nil {
		status = "due"
		if t, _ := time.Parse(time.RFC3339, *due); now.Before(t) {
			status = "upcoming"
		} else if pastLimit(posts) {
			status = content.MissingPastLimit.String()
		}
	}
	f.Status = []fact{{"Batch", batch}, {"Check-in", checkIn}, {"Posts read", postsRead}, {"Opened", fmtDay(when(&now), due)}, {"Status", status}}
}

func postsPage(tx *sql.Tx, r *http.Request, now time.Time, f frame) (any, error) {
	both, err := readShown(tx, r.PathValue("batch"), r.PathValue("check_in"), now)
	if err != nil {
		return nil, err
	}
	read := both.step1
	v := postsView{frame: f, Read: read}
	v.Labels = pageRoute(read.Next) + "?" + url.Values{"step1": {read.NumbersDigest}}.Encode()
	if v.Nav != nil {
		v.Nav.Next = v.Labels
	}
	v.Title = read.Batch + " · " + read.CheckIn + " · which Posts worked?"
	var statuses, metrics []string
	for _, p := range read.Posts {
		statuses = append(statuses, p.Status)
		for _, n := range p.Numbers {
			if n.Value != nil && !slices.Contains(metrics, n.Metric) {
				metrics = append(metrics, n.Metric)
			}
		}
	}
	readStatus(&v.frame, read.Batch, read.CheckIn, read.DueAt, statuses, now)
	v.PastLimit = pastLimit(statuses)
	if len(both.step2.Calls) > 0 {
		v.Status[len(v.Status)-1].Value = "called"
	}
	v.Metric = pick(r, metrics)
	v.Chips = chips(metrics, v.Metric, nil)
	v.Columns = metrics
	for _, p := range read.Posts {
		row := evidenceRow{Post: p, Missing: postMissing(p.Status)}
		for _, m := range metrics {
			row.Cells = append(row.Cells, numberIn(p, m))
		}
		v.Evidence = append(v.Evidence, row)
	}
	v.Benchmarks = shown(number{Metric: v.Metric}).Benchmarks
	for _, m := range read.Medians {
		if m.Metric == v.Metric {
			v.Medians = append(v.Medians, m)
		}
	}
	v.Plot = strip(read.Posts, v.Metric)
	return v, nil
}

func pick(r *http.Request, metrics []string) string {
	if m := r.URL.Query().Get("metric"); slices.Contains(metrics, m) {
		return m
	}
	if len(metrics) == 0 || slices.Contains(metrics, "views") {
		return "views"
	}
	return metrics[0]
}

func chips(metrics []string, on string, keep url.Values) []chip {
	var out []chip
	for _, m := range metrics {
		q := url.Values{"metric": {m}}
		for k, v := range keep {
			q[k] = v
		}
		out = append(out, chip{Name: m, Href: "?" + q.Encode(), On: m == on})
	}
	return out
}

func numberIn(p batchPost, metric string) *shownNumber {
	for i := range p.Numbers {
		if p.Numbers[i].Metric == metric {
			return &p.Numbers[i]
		}
	}
	return nil
}

const (
	plotWidth = 900.0
	plotLeft  = 300.0
	rowHeight = 28.0
	floor     = 1.0 / 64
)

func strip(posts []batchPost, metric string) plot {
	lo, hi := 0.25, 4.0
	for _, p := range posts {
		if n := numberIn(p, metric); n != nil && n.Multiple != nil {
			x := math.Max(*n.Multiple, floor)
			lo, hi = math.Min(lo, x), math.Max(hi, x)
		}
	}
	lo, hi = lo/1.3, hi*1.3
	right := plotWidth - 70
	at := func(x float64) float64 {
		x = math.Max(x, floor)
		return plotLeft + (math.Log(x)-math.Log(lo))/(math.Log(hi)-math.Log(lo))*(right-plotLeft)
	}
	pl := plot{Width: plotWidth, Left: plotLeft, Axis: rowHeight * float64(len(posts))}
	pl.Height, pl.LabelY, pl.One = pl.Axis+24, pl.Axis+16, at(1)
	for _, t := range []float64{0.125, 0.25, 0.5, 1, 2, 4, 8, 16, 32, 64} {
		if t >= lo && t <= hi {
			pl.Ticks = append(pl.Ticks, tick{X: at(t), Label: trimZero(fmt.Sprintf("%.3f", t)) + "×", One: t == 1})
		}
	}
	for i, p := range posts {
		y := float64(i)*rowHeight + rowHeight/2
		row := plotRow{Y: y, TextY: y + 4, Platform: platformName(p.Platform), Piece: p.Piece, Href: pageRoute(p.Route), X: at(1), Tone: "x-none", Text: "—"}
		if n := numberIn(p, metric); n != nil {
			switch {
			case n.Multiple != nil:
				row.X, row.Multiple, row.Tone, row.Text = at(*n.Multiple), true, tone(n.Multiple), fmtMultiple(n.Multiple)
			case n.ValueMissing != (content.MissingReason{}):
				row.Text = n.ValueMissing.String()
			default:
				row.Text = n.MultipleMissing.String()
			}
		} else if why := postMissing(p.Status); why != nil {
			row.Text = why.String()
		}
		if n := numberIn(p, metric); n != nil {
			row.Late = n.Late != nil && *n.Late
		}
		row.TextX = row.X + 13
		pl.Rows = append(pl.Rows, row)
	}
	return pl
}

type labelsView struct {
	frame
	Read   labelsScreen
	Metric string
	Chips  []chip
	Groups []labelGroup
	Posts  string
	Call   callForm
}

type callForm struct {
	Due         bool
	PastLimit   bool
	Seen        bool
	Step1       string
	Route       string
	Step1Digest string
	Step2Digest string
	Metrics     []string
	Calls       []callLine
}

func labelsPage(tx *sql.Tx, r *http.Request, now time.Time, f frame) (any, error) {
	shown, err := readShown(tx, r.PathValue("batch"), r.PathValue("check_in"), now)
	if err != nil {
		return nil, err
	}
	read, step1 := shown.step2, shown.step1
	v := labelsView{frame: f, Read: read, Posts: pageRoute(batchRoute(read.Batch, read.CheckIn))}
	v.Title = read.Batch + " · " + read.CheckIn + " · which Labels keep working?"
	seen := r.URL.Query().Get("step1")
	v.Call = callForm{Due: step1.due != nil && !now.Before(*step1.due), Seen: digestShape.MatchString(seen), Step1: v.Posts, Route: read.CallRoute, Step1Digest: seen, Step2Digest: read.NumbersDigest, Calls: read.Calls}
	var statuses []string
	for _, p := range step1.Posts {
		statuses = append(statuses, p.Status)
		for _, n := range p.Numbers {
			if n.Value != nil && !slices.Contains(v.Call.Metrics, n.Metric) {
				v.Call.Metrics = append(v.Call.Metrics, n.Metric)
			}
		}
	}
	readStatus(&v.frame, read.Batch, read.CheckIn, step1.DueAt, statuses, now)
	v.Call.PastLimit = pastLimit(statuses)
	if len(read.Calls) > 0 {
		v.Status[len(v.Status)-1].Value = "called"
	}
	names, _ := metricOrder()
	var metrics []string
	for _, m := range names {
		if slices.ContainsFunc(read.Groups, func(g labelGroup) bool { return g.Metric == m && g.Multiples > 0 }) {
			metrics = append(metrics, m)
		}
	}
	v.Metric = pick(r, metrics)
	var keep url.Values
	if v.Call.Seen {
		keep = url.Values{"step1": {seen}}
	}
	v.Chips = chips(metrics, v.Metric, keep)
	for _, g := range read.Groups {
		if g.Metric == v.Metric {
			v.Groups = append(v.Groups, g)
		}
	}
	return v, nil
}

var digestShape = regexp.MustCompile(`^[0-9a-f]{64}$`)

type pieceCell struct {
	CheckIn string
	Status  string
	Numbers []number
}

type pieceRow struct {
	Post  postGrid
	Cells []pieceCell
}

type pieceView struct {
	frame
	Piece  pieceScreen
	Job    string
	Lead   map[string]bool
	Labels []fact
	Rows   []pieceRow
}

func piecePage(tx *sql.Tx, r *http.Request, now time.Time, f frame) (any, error) {
	p, err := piece(tx, r.PathValue("piece"), now)
	if err != nil {
		return nil, err
	}
	v := pieceView{frame: f, Piece: p, Lead: map[string]bool{"views": true}}
	v.Title = "Piece " + p.Piece.Name
	if job := p.Labels["job"]; job != nil {
		v.Job = *job
		for _, m := range content.Leading(*job) {
			v.Lead[string(m)] = true
		}
	}
	if p.Labels != nil {
		for _, d := range content.Dimensions {
			if l := p.Labels[string(d)]; l != nil {
				v.Labels = append(v.Labels, fact{metricName(string(d)), *l})
			}
		}
		if t := p.Labels["tactic"]; t != nil {
			v.Labels = append(v.Labels, fact{"tactic", *t})
		}
	}
	for _, g := range p.Posts {
		row := pieceRow{Post: g}
		for _, c := range g.CheckIns {
			cell := pieceCell{CheckIn: c.CheckIn, Status: c.Status}
			for _, n := range c.Numbers {
				if n.Value != nil || v.Lead[n.Metric] {
					cell.Numbers = append(cell.Numbers, n)
				}
			}
			row.Cells = append(row.Cells, cell)
		}
		v.Rows = append(v.Rows, row)
	}
	return v, nil
}

type packagingView struct {
	frame
	Post    string
	Piece   string
	CheckIn string
}

func packagingPage(tx *sql.Tx, r *http.Request, _ time.Time, f frame) (any, error) {
	v := packagingView{frame: f, Post: r.PathValue("post"), CheckIn: r.PathValue("check_in")}
	err := tx.QueryRow(`SELECT piece_id FROM posts WHERE id = ?`, v.Post).Scan(&v.Piece)
	if errors.Is(err, sql.ErrNoRows) {
		err = fmt.Errorf("no Post %q: %w", v.Post, errNotFound)
	}
	if err != nil {
		return nil, err
	}
	v.Title = "Packaging read · " + v.Post + " · " + v.CheckIn
	v.Status = []fact{{"Read", "packaging · " + v.CheckIn}, {"Post", v.Post}, {"Status", "not built yet"}}
	return v, nil
}

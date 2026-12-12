package page

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

type pieceScreen struct {
	AsOf          *string               `json:"as_of"`
	Piece         pieceRef              `json:"piece"`
	Labels        map[string]*string    `json:"labels"`
	LabelsMissing content.MissingReason `json:"labels_missing,omitzero"`
	CheckIns      []string              `json:"check_ins"`
	Posts         []postGrid            `json:"posts"`
	Packaging     []packagingRead       `json:"packaging"`
	Calls         []callLine            `json:"calls"`
}

type pieceRef struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Batch *string `json:"batch"`
}

type postGrid struct {
	ID        string     `json:"id"`
	Platform  string     `json:"platform"`
	URL       *string    `json:"url"`
	PublishAt *string    `json:"publish_at"`
	AgeFrom   string     `json:"age_from"`
	CheckIns  []gridCell `json:"check_ins"`
}

type gridCell struct {
	CheckIn     string   `json:"check_in"`
	DueAt       *string  `json:"due_at"`
	Status      string   `json:"status"`
	NumbersRead int      `json:"numbers_read"`
	Numbers     []number `json:"numbers"`
}

type number struct {
	Metric              string                `json:"metric"`
	Unit                content.Unit          `json:"unit"`
	PerView             bool                  `json:"per_view,omitempty"`
	Value               *float64              `json:"value"`
	ValueMissing        content.MissingReason `json:"value_missing,omitzero"`
	ReadAt              *string               `json:"read_at,omitempty"`
	AgeReadHours        *float64              `json:"age_read_hours,omitempty"`
	Late                *bool                 `json:"late,omitempty"`
	PastLimitHours      *float64              `json:"past_limit_hours,omitempty"`
	Source              string                `json:"source,omitempty"`
	Baseline            *float64              `json:"baseline"`
	BaselinePosts       int                   `json:"baseline_posts"`
	BaselineType        *string               `json:"baseline_type"`
	BaselineTypeMissing content.MissingReason `json:"baseline_type_missing,omitzero"`
	Multiple            *float64              `json:"multiple"`
	MultipleMissing     content.MissingReason `json:"multiple_missing,omitzero"`
}

type packagingRead struct {
	Post    string   `json:"post"`
	CheckIn string   `json:"check_in"`
	Numbers []number `json:"numbers"`
}

var packagingMetrics = []content.Metric{"thumbnail_impressions", "thumbnail_ctr_percent", "average_watch_seconds"}

func piece(tx *sql.Tx, id string, now time.Time) (pieceScreen, error) {
	out := pieceScreen{AsOf: when(&now), Posts: []postGrid{}, Packaging: []packagingRead{}}
	var batch sql.NullString
	err := tx.QueryRow(`SELECT id, name, batch FROM pieces WHERE lower(id) = lower(?)`, id).Scan(&out.Piece.ID, &out.Piece.Name, &batch)
	if errors.Is(err, sql.ErrNoRows) {
		return out, fmt.Errorf("no Piece %q: %w", id, errNotFound)
	}
	if err != nil {
		return out, err
	}
	if batch.Valid {
		out.Piece.Batch = &batch.String
	}
	if err := pieceLabels(tx, &out); err != nil {
		return out, err
	}
	for _, c := range content.CheckIns {
		out.CheckIns = append(out.CheckIns, c.Name)
	}
	posts, err := store.Posts(tx, out.Piece.ID)
	if err != nil {
		return out, err
	}
	for _, p := range posts {
		if p.Piece != out.Piece.ID {
			continue
		}
		g, err := grid(tx, p, now)
		if err != nil {
			return out, err
		}
		out.Posts = append(out.Posts, g)
		out.Packaging = append(out.Packaging, packaging(g)...)
	}
	out.Calls, err = batchCalls(tx, out.Piece.Batch)
	return out, err
}

func pieceLabels(tx *sql.Tx, out *pieceScreen) error {
	rows, err := store.Labels(tx, out.Piece.ID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if r.Piece != out.Piece.ID || !r.Registered {
			continue
		}
		out.Labels = map[string]*string{}
		for _, d := range content.Dimensions {
			if v, ok := r.Labels[d]; ok {
				out.Labels[string(d)] = &v
			} else {
				out.Labels[string(d)] = nil
			}
		}
		out.Labels["tactic"] = nil
		if r.Tactic != "" {
			out.Labels["tactic"] = &r.Tactic
		}
		return nil
	}
	out.LabelsMissing = content.MissingNotRegistered
	return nil
}

func grid(tx *sql.Tx, p store.PostRow, now time.Time) (postGrid, error) {
	g := postGrid{ID: p.ID, Platform: p.Platform, PublishAt: when(p.Origin), AgeFrom: p.AgeFrom}
	if p.URL != "" {
		g.URL = &p.URL
	}
	obs, err := store.Observations(tx, p.ID)
	if err != nil {
		return g, err
	}
	multiples, err := store.Multiples(tx, p.ID)
	if err != nil {
		return g, err
	}
	judged := map[[2]string]store.MultipleRow{}
	for _, m := range multiples {
		judged[[2]string{m.CheckIn, m.Metric}] = m
	}
	units := map[string]content.Unit{}
	for _, m := range content.Metrics() {
		units[string(m.Name)] = m.Unit
	}
	platform := content.Platform(p.Platform)
	for _, c := range content.CheckIns {
		status, read, _, due := store.CheckInStatus(c, obs, now)
		cell := gridCell{CheckIn: c.Name, DueAt: when(due), Status: status, NumbersRead: read, Numbers: []number{}}
		for _, o := range obs {
			if o.CheckIn != c.Name || o.Status == string(content.NotOnPlatform) {
				continue
			}
			n := number{Metric: o.Metric, Unit: units[o.Metric]}
			if o.Status != string(content.Read) {
				why := whyMissing(c, o.Metric, obs, due, now)
				n.ValueMissing, n.MultipleMissing = why, why
				cell.Numbers = append(cell.Numbers, n)
				continue
			}
			n.Value, n.ReadAt, n.Source = o.Value, when(o.ReadAt), o.Source
			n.AgeReadHours, n.Late = readAge(obs, c, o.Metric)
			judge(&n, judged[[2]string{c.Name, o.Metric}])
			cell.Numbers = append(cell.Numbers, n)
		}
		if !c.ViewsOnly {
			for _, pv := range content.PerViews() {
				if !platform.Has(pv.Of) {
					continue
				}
				n := number{Metric: string(pv.Name), Unit: content.UnitPercent, PerView: true}
				if m, ok := judged[[2]string{c.Name, string(pv.Name)}]; ok {
					v := m.Value
					n.Value = &v
					n.AgeReadHours, n.Late = readAge(obs, c, "views", string(pv.Of))
					judge(&n, m)
				} else {
					why := whyMissing(c, string(pv.Name), obs, due, now)
					n.ValueMissing, n.MultipleMissing = why, why
				}
				cell.Numbers = append(cell.Numbers, n)
			}
		}
		g.CheckIns = append(g.CheckIns, cell)
	}
	return g, nil
}

func whyMissing(c content.CheckIn, metric string, obs []store.ObservationRow, due *time.Time, now time.Time) content.MissingReason {
	for _, pv := range content.PerViews() {
		if string(pv.Name) == metric && readIn(obs, c.Name, "views") && readIn(obs, c.Name, string(pv.Of)) {
			return content.MissingNoViews
		}
	}
	return missingReason(c, due, now)
}

func readAge(obs []store.ObservationRow, c content.CheckIn, metrics ...string) (*float64, *bool) {
	var age *float64
	late := false
	for _, o := range obs {
		if o.CheckIn != c.Name || o.Status != string(content.Read) || o.Age == nil || !slices.Contains(metrics, o.Metric) {
			continue
		}
		if age == nil || *o.Age > *age {
			age = o.Age
		}
		late = late || *o.Age > c.LateAfter().Hours()
	}
	return age, &late
}

func readIn(obs []store.ObservationRow, checkIn, metric string) bool {
	for _, o := range obs {
		if o.CheckIn == checkIn && o.Metric == metric && o.Status == string(content.Read) {
			return true
		}
	}
	return false
}

func judge(n *number, m store.MultipleRow) {
	n.Baseline, n.BaselinePosts, n.PastLimitHours = m.Baseline, m.BaselinePosts, m.PastLimitHours
	if m.BaselineType == "" {
		n.BaselineTypeMissing = content.MissingTypeUnknown
	} else {
		n.BaselineType = &m.BaselineType
	}
	if m.Multiple == nil {
		n.MultipleMissing = content.MissingNoBaseline
		return
	}
	x := round(*m.Multiple)
	n.Multiple = &x
}

func packaging(g postGrid) []packagingRead {
	if g.Platform != string(content.YouTube) {
		return nil
	}
	var out []packagingRead
	for _, c := range g.CheckIns {
		read := packagingRead{Post: g.ID, CheckIn: c.CheckIn}
		found := false
		for _, n := range c.Numbers {
			if slices.Contains(packagingMetrics, content.Metric(n.Metric)) {
				read.Numbers = append(read.Numbers, n)
				found = found || n.Value != nil
			}
		}
		if found {
			out = append(out, read)
		}
	}
	return out
}

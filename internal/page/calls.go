package page

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"mime"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

type callLine struct {
	ID         int64   `json:"id"`
	MadeOn     string  `json:"made_on"`
	Batch      string  `json:"batch"`
	CheckIn    string  `json:"check_in"`
	Worked     *string `json:"worked"`
	DidNotWork *string `json:"did_not_work"`
	ToRepeat   *string `json:"to_repeat"`
	MovedBy    *string `json:"moved_by"`
	RecordedAt *string `json:"recorded_at"`
	Route      string  `json:"route"`
}

func said(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func line(c store.Call) callLine {
	return callLine{ID: c.ID, MadeOn: c.MadeOn, Batch: c.Batch, CheckIn: c.CheckIn, Worked: said(c.Worked), DidNotWork: said(c.DidNotWork),
		ToRepeat: said(c.ToRepeat), MovedBy: said(c.MovedBy), RecordedAt: when(&c.RecordedAt), Route: batchRoute(c.Batch, c.CheckIn)}
}

type callRequest struct {
	Worked     string `json:"worked"`
	DidNotWork string `json:"did_not_work"`
	ToRepeat   string `json:"to_repeat"`
	MovedBy    string `json:"moved_by"`
}

type savedCall struct {
	Call   callLine `json:"call"`
	Backup string   `json:"backup,omitempty"`
}

func (s *Server) saveCall(w http.ResponseWriter, r *http.Request) {
	if s.Save == nil {
		reply(w, http.StatusServiceUnavailable, problem{"this server saves no Calls"})
		return
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		reply(w, http.StatusUnsupportedMediaType, problem{"a Call is sent as application/json"})
		return
	}
	var req callRequest
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64<<10))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		reply(w, http.StatusBadRequest, problem{"a Call is {worked, did_not_work, to_repeat, moved_by}: " + err.Error()})
		return
	}
	for _, f := range []*string{&req.Worked, &req.DidNotWork, &req.ToRepeat, &req.MovedBy} {
		*f = strings.TrimSpace(*f)
	}
	if req.Worked == "" && req.DidNotWork == "" && req.ToRepeat == "" {
		reply(w, http.StatusBadRequest, problem{"a Call says what worked, what didn't or what to repeat"})
		return
	}
	if names, _ := metricOrder(); req.MovedBy != "" && !slices.Contains(names, req.MovedBy) {
		reply(w, http.StatusBadRequest, problem{fmt.Sprintf("moved_by %q is not a metric or per-view metric", req.MovedBy)})
		return
	}
	now := s.now()
	c := store.Call{MadeOn: pacificDay(now), Batch: r.PathValue("batch"), CheckIn: r.PathValue("check_in"), Worked: req.Worked,
		DidNotWork: req.DidNotWork, ToRepeat: req.ToRepeat, MovedBy: req.MovedBy, RecordedAt: now}
	if code, err := s.shown(r, &c, now); err != nil {
		reply(w, code, problem{err.Error()})
		return
	}
	var err error
	saved := savedCall{}
	if c.ID, saved.Backup, err = s.Save(c); err != nil {
		reply(w, http.StatusInternalServerError, problem{err.Error()})
		return
	}
	saved.Call = line(c)
	reply(w, http.StatusCreated, saved)
}

func (s *Server) shown(r *http.Request, c *store.Call, now time.Time) (int, error) {
	db, err := store.Open(s.dataDir)
	if err != nil {
		return http.StatusServiceUnavailable, err
	}
	defer func() { _ = db.Close() }()
	tx, err := db.BeginTx(r.Context(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return http.StatusServiceUnavailable, err
	}
	defer func() { _ = tx.Rollback() }()
	step1, err := batchRead(tx, c.Batch, c.CheckIn, now)
	if errors.Is(err, errNotFound) {
		return http.StatusNotFound, err
	}
	if err != nil {
		return http.StatusInternalServerError, err
	}
	if step1.due == nil || now.Before(*step1.due) {
		return http.StatusConflict, fmt.Errorf("the %s read of %s is not due yet, so it takes no Call", c.CheckIn, c.Batch)
	}
	step2, err := labelRead(tx, c.Batch, c.CheckIn, now)
	if err != nil {
		return http.StatusInternalServerError, err
	}
	for _, part := range []struct {
		to *json.RawMessage
		v  any
	}{{&c.PostsShown, step1.Posts}, {&c.MediansShown, step1.Medians}, {&c.LabelsShown, step2.Groups}} {
		if *part.to, err = json.Marshal(part.v); err != nil {
			return http.StatusInternalServerError, err
		}
	}
	return 0, nil
}

func lastCall(tx *sql.Tx) (*callLine, error) {
	calls, err := store.Calls(tx, "")
	if err != nil || len(calls) == 0 {
		return nil, err
	}
	l := line(calls[0])
	return &l, nil
}

func batchCalls(tx *sql.Tx, batch *string) ([]callLine, error) {
	out := []callLine{}
	if batch == nil {
		return out, nil
	}
	calls, err := store.Calls(tx, *batch)
	for _, c := range calls {
		out = append(out, line(c))
	}
	return out, err
}

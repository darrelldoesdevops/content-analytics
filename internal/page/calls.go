package page

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	Worked        string `json:"worked"`
	DidNotWork    string `json:"did_not_work"`
	ToRepeat      string `json:"to_repeat"`
	MovedBy       string `json:"moved_by"`
	NumbersDigest string `json:"numbers_digest"`
}

type savedCall struct {
	Call   callLine `json:"call"`
	Backup string   `json:"backup,omitempty"`
}

type refusal struct {
	code int
	err  error
}

func (r *refusal) Error() string { return r.err.Error() }

func refuse(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	if r := (*refusal)(nil); errors.As(err, &r) {
		code = r.code
	}
	reply(w, code, problem{err.Error()})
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
		reply(w, http.StatusBadRequest, problem{"a Call is {worked, did_not_work, to_repeat, moved_by, numbers_digest}: " + err.Error()})
		return
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		reply(w, http.StatusBadRequest, problem{"a Call is one JSON object, with nothing after it"})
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
	if req.NumbersDigest == "" {
		reply(w, http.StatusBadRequest, problem{"a Call sends back numbers_digest from the Batch read it is about"})
		return
	}
	now := s.now()
	c := store.Call{MadeOn: pacificDay(now), Batch: r.PathValue("batch"), CheckIn: r.PathValue("check_in"), Worked: req.Worked,
		DidNotWork: req.DidNotWork, ToRepeat: req.ToRepeat, MovedBy: req.MovedBy, RecordedAt: now}
	db, err := store.Open(s.dataDir)
	if err != nil {
		reply(w, http.StatusServiceUnavailable, problem{err.Error()})
		return
	}
	defer func() { _ = db.Close() }()
	if err := stillShown(r.Context(), db, &c, req.NumbersDigest, now); err != nil {
		refuse(w, err)
		return
	}
	saved := savedCall{}
	if c.ID, saved.Backup, err = s.Save(c.Batch, c.CheckIn, func(db *sql.DB) (int64, error) {
		if err := stillShown(r.Context(), db, &c, req.NumbersDigest, now); err != nil {
			return 0, err
		}
		return store.InsertCall(db, c)
	}); err != nil {
		refuse(w, err)
		return
	}
	saved.Call = line(c)
	reply(w, http.StatusCreated, saved)
}

func stillShown(ctx context.Context, db *sql.DB, c *store.Call, digest string, now time.Time) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return &refusal{http.StatusServiceUnavailable, err}
	}
	defer func() { _ = tx.Rollback() }()
	read, err := readShown(tx, c.Batch, c.CheckIn, now)
	if errors.Is(err, errNotFound) {
		return &refusal{http.StatusNotFound, err}
	}
	if err != nil {
		return err
	}
	if read.step1.due == nil || now.Before(*read.step1.due) {
		return &refusal{http.StatusConflict, fmt.Errorf("the %s read of %s is not due yet, so it takes no Call", c.CheckIn, c.Batch)}
	}
	if read.step1.NumbersDigest != digest {
		return &refusal{http.StatusConflict, fmt.Errorf("the numbers changed since you loaded the %s read of %s; reload it and make the Call again", c.CheckIn, c.Batch)}
	}
	c.PostsShown, c.MediansShown, c.LabelsShown = read.posts, read.medians, read.labels
	return nil
}

type shownRead struct {
	step1                  batchScreen
	step2                  labelsScreen
	posts, medians, labels json.RawMessage
}

func readShown(tx *sql.Tx, batch, checkIn string, now time.Time) (shownRead, error) {
	var r shownRead
	var err error
	if r.step1, err = batchRead(tx, batch, checkIn, now); err != nil {
		return r, err
	}
	if r.step2, err = labelRead(tx, batch, checkIn, now); err != nil {
		return r, err
	}
	sum := sha256.New()
	for _, part := range []struct {
		to *json.RawMessage
		v  any
	}{{&r.posts, r.step1.Posts}, {&r.medians, r.step1.Medians}, {&r.labels, r.step2.Groups}} {
		if *part.to, err = json.Marshal(part.v); err != nil {
			return r, err
		}
		sum.Write(*part.to)
	}
	r.step1.NumbersDigest = hex.EncodeToString(sum.Sum(nil))
	r.step2.NumbersDigest = r.step1.NumbersDigest
	return r, nil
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

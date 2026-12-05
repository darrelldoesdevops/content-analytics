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
	Worked      string `json:"worked"`
	DidNotWork  string `json:"did_not_work"`
	ToRepeat    string `json:"to_repeat"`
	MovedBy     string `json:"moved_by"`
	Step1Digest string `json:"step1_digest"`
	Step2Digest string `json:"step2_digest"`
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

// Busy marks err as a Call that was not saved because another ca command
// holds the data folder's write lock; the POST answers 503.
func Busy(err error) error { return &refusal{http.StatusServiceUnavailable, err} }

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
		if tooBig := (*http.MaxBytesError)(nil); errors.As(err, &tooBig) {
			reply(w, http.StatusBadRequest, problem{fmt.Sprintf("a Call is too large: keep it under %d KB of text", tooBig.Limit>>10)})
			return
		}
		reply(w, http.StatusBadRequest, problem{"a Call is {worked, did_not_work, to_repeat, moved_by, step1_digest, step2_digest}: " + err.Error()})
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
	sent := [2]string{req.Step1Digest, req.Step2Digest}
	if slices.Contains(sent[:], "") {
		reply(w, http.StatusBadRequest, problem{"a Call sends back step1_digest and step2_digest: the numbers_digest of each step of the Batch read it is about"})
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
	if err := stillShown(r.Context(), db, &c, sent, now); err != nil {
		refuse(w, err)
		return
	}
	saved := savedCall{}
	if c.ID, saved.Backup, err = s.Save(c.Batch, c.CheckIn, func(db *sql.DB) (int64, error) {
		if err := stillShown(r.Context(), db, &c, sent, now); err != nil {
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

func stillShown(ctx context.Context, db *sql.DB, c *store.Call, sent [2]string, now time.Time) error {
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
	var statuses []string
	for _, p := range read.step1.Posts {
		statuses = append(statuses, p.Status)
	}
	if pastLimit(statuses) {
		return &refusal{http.StatusConflict, fmt.Errorf("the %s read of %s is past limit: no Post was read in time, so it takes no Call", c.CheckIn, c.Batch)}
	}
	for i, d := range [2]string{read.step1.NumbersDigest, read.step2.NumbersDigest} {
		if d != sent[i] {
			return &refusal{http.StatusConflict, fmt.Errorf("the numbers changed on step %d of the %s read of %s since you loaded it; reload it and make the Call again", i+1, c.CheckIn, c.Batch)}
		}
	}
	c.PostsShown, c.MediansShown, c.CheckoutShown, c.LabelsShown = read.posts, read.medians, read.checkout, read.labels
	c.PreviousBatch = read.step1.PreviousBatch
	return nil
}

type shownRead struct {
	step1                            batchScreen
	step2                            labelsScreen
	posts, medians, checkout, labels json.RawMessage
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
	one, two := r.step1, r.step2
	one.AsOf = nil
	two.AsOf, two.Calls = nil, nil
	for _, part := range []struct {
		to *string
		v  any
	}{{&r.step1.NumbersDigest, one}, {&r.step2.NumbersDigest, two}} {
		b, err := json.Marshal(part.v)
		if err != nil {
			return r, err
		}
		sum := sha256.Sum256(b)
		*part.to = hex.EncodeToString(sum[:])
	}
	for _, part := range []struct {
		to *json.RawMessage
		v  any
	}{{&r.posts, r.step1.Posts}, {&r.medians, r.step1.Medians}, {&r.checkout, r.step1.CheckoutVisits}, {&r.labels, r.step2.Groups}} {
		if *part.to, err = json.Marshal(part.v); err != nil {
			return r, err
		}
	}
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

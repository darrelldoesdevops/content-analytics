// Package page shows the decision page as HTML (GET /, the Batch read at
// /batches/..., the Piece at /pieces/{piece} and its side drawer at
// .../drawer, the packaging read placeholder at /posts/...), drawn by the
// html/template files and CSS embedded from templates/ and assets/, and
// answers the same screens as JSON, read from data/store.sqlite: GET /api/home, GET /api/pieces/{piece}, and the Batch
// read in two steps, GET /api/batches/{batch}/check-ins/{check_in} ("which
// Posts worked?") and .../labels ("which Labels keep working?"). Each GET
// reads the store inside one read transaction, so a running Daily pass is
// never blocked for longer than one request and a request never sees half a
// write. Each step carries numbers_digest, a digest of everything it shows
// but as_of and the Calls listed. POST .../calls saves a Call through
// Server.Save, the one write, only while both steps still match the digests
// it sends back as step1_digest and step2_digest. The
// page asks and Darrell decides: no answer holds advice or flags.
//
// A number that is missing is JSON null, and the field beside it named
// <field>_missing says why, one of: "not yet read", "past limit",
// "no baseline yet", "no publish time" (the Post's age is unknown), "views is
// 0" (a per-view rate with nothing to divide by), "not registered" (a Piece
// with no Labels, or no Job Label), "type unknown" (a Post whose type is
// unknown, so its Baseline takes every Post on the Platform) or "too few" (a
// Label group of fewer than 4 Posts, or fewer than 4 with a Multiple). A
// Batch median compares Posts of the same type; with no earlier Posts of that
// Platform and type to set it against, it is "no baseline yet". When the
// earlier Posts are missing the number, previous_missing lists each reason
// with its Post count, most first, ties in the fixed reason order, as in
// "past limit (3), views is 0 (1)". The one exception is a checkout
// day Vercel refused, whose reason is Vercel's own words, on home and in a
// Batch read's checkout visits. A missing number is never 0. The reasons are content.MissingReason values.
//
// A judged number's baseline_type names the Posts its Baseline takes: short,
// long_form or live. It is null until the number is read.
package page

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

var errNotFound = errors.New("not found")

// Server serves the screens from the store in dataDir, judging what is due
// by now. Save, when set, runs write on the store opened for writing, inside
// the data folder's write lock, then backs the store up with a commit naming
// the Batch and Check-in. It returns write's id and what the backup did.
// Without Save, a Call is refused.
type Server struct {
	Save    func(batch, checkIn string, write func(*sql.DB) (int64, error)) (int64, string, error)
	dataDir string
	now     func() time.Time
	mux     *http.ServeMux
}

// Handler is a Server over the store in dataDir.
func Handler(dataDir string, now func() time.Time) *Server {
	s := &Server{dataDir: dataDir, now: now, mux: http.NewServeMux()}
	s.mux.Handle("GET /api/home", screen(dataDir, func(tx *sql.Tx, _ *http.Request) (any, error) { return home(tx, now()) }))
	s.mux.Handle("GET /api/pieces/{piece}", screen(dataDir, func(tx *sql.Tx, r *http.Request) (any, error) {
		return piece(tx, r.PathValue("piece"), now())
	}))
	s.mux.Handle("GET /api/batches/{batch}/check-ins/{check_in}", screen(dataDir, func(tx *sql.Tx, r *http.Request) (any, error) {
		read, err := readShown(tx, r.PathValue("batch"), r.PathValue("check_in"), now())
		return read.step1, err
	}))
	s.mux.Handle("GET /api/batches/{batch}/check-ins/{check_in}/labels", screen(dataDir, func(tx *sql.Tx, r *http.Request) (any, error) {
		read, err := readShown(tx, r.PathValue("batch"), r.PathValue("check_in"), now())
		return read.step2, err
	}))
	s.mux.HandleFunc("POST /api/batches/{batch}/check-ins/{check_in}/calls", s.saveCall)
	pages(s.mux, dataDir, now)
	s.mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		reply(w, http.StatusNotFound, problem{fmt.Sprintf("no screen at %s; try /api/home", r.URL.Path)})
	})
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if host, _, err := net.SplitHostPort(r.Host); err != nil || (host != "127.0.0.1" && host != "localhost") {
		reply(w, http.StatusMisdirectedRequest, problem{fmt.Sprintf("ca serve answers only 127.0.0.1 or localhost, not %q", r.Host)})
		return
	}
	s.mux.ServeHTTP(w, r)
}

type problem struct {
	Error string `json:"error"`
}

func screen(dataDir string, answer func(*sql.Tx, *http.Request) (any, error)) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		db, err := store.Open(dataDir)
		if err != nil {
			reply(w, http.StatusServiceUnavailable, problem{err.Error()})
			return
		}
		defer func() { _ = db.Close() }()
		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			reply(w, http.StatusServiceUnavailable, problem{err.Error()})
			return
		}
		body, err := answer(tx, r)
		_ = tx.Rollback()
		switch {
		case errors.Is(err, errNotFound):
			reply(w, http.StatusNotFound, problem{err.Error()})
		case err != nil:
			reply(w, http.StatusInternalServerError, problem{err.Error()})
		default:
			reply(w, http.StatusOK, body)
		}
	})
}

func reply(w http.ResponseWriter, code int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	_ = enc.Encode(body)
}

func when(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := t.In(content.Pacific).Format(time.RFC3339)
	return &s
}

func round(v float64) float64 { return math.Round(v*100) / 100 }

func missingReason(c content.CheckIn, due *time.Time, now time.Time) content.MissingReason {
	switch {
	case due == nil:
		return content.MissingNoPublishTime
	case c.SpanDue(*due).At(now) == content.PastLimit:
		return content.MissingPastLimit
	default:
		return content.MissingNotYetRead
	}
}

func pacificDay(t time.Time) string { return t.In(content.Pacific).Format(time.DateOnly) }

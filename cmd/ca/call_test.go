package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/page"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func postCall(t *testing.T, h http.Handler, path, contentType, body string) (int, map[string]any) {
	t.Helper()
	return sendCall(t, h, http.MethodPost, path, contentType, body)
}

func sendCall(t *testing.T, h http.Handler, method, path, contentType, body string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "127.0.0.1:8047"
	req.Header.Set("Content-Type", contentType)
	h.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s: %v\n%s", method, path, err, rec.Body)
	}
	return rec.Code, out
}

func startServe(t *testing.T, data string, at time.Time, args ...string) (*page.Server, *bytes.Buffer) {
	t.Helper()
	var log bytes.Buffer
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	h, ln, err := prepareServe(fs, &data, append([]string{"--port", "0"}, args...), &printer{w: &log}, func() time.Time { return at })
	if err != nil {
		t.Fatal(err)
	}
	if err := ln.Close(); err != nil {
		t.Fatal(err)
	}
	return h, &log
}

func callServer(t *testing.T, data string, at time.Time) (*page.Server, *bytes.Buffer) {
	t.Helper()
	return startServe(t, data, at)
}

func rawGet(t *testing.T, h http.Handler, path string) map[string]json.RawMessage {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = "127.0.0.1:8047"
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %v\n%s", path, err, rec.Body)
	}
	return out
}

func compact(t *testing.T, b []byte) string {
	t.Helper()
	var buf bytes.Buffer
	if err := json.Compact(&buf, b); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func digestOf(t *testing.T, read map[string]json.RawMessage) string {
	t.Helper()
	var d string
	if err := json.Unmarshal(read["numbers_digest"], &d); err != nil || d == "" {
		t.Fatalf("no numbers_digest in the read: %q %v", read["numbers_digest"], err)
	}
	return d
}

func callBody(fields, digest string) string {
	return fmt.Sprintf(`{%s, "numbers_digest": %q}`, fields, digest)
}

func openStore(t *testing.T, data string) *sql.DB {
	t.Helper()
	db, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func callCount(t *testing.T, data string) int {
	t.Helper()
	var n int
	if err := openStore(t, data).QueryRow(`SELECT count(*) FROM calls`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func shownRow(t *testing.T, data string, id int) (posts, medians, labels string) {
	t.Helper()
	if err := openStore(t, data).QueryRow(`SELECT posts_shown, medians_shown, labels_shown FROM calls WHERE id = ?`, id).Scan(&posts, &medians, &labels); err != nil {
		t.Fatal(err)
	}
	return posts, medians, labels
}

func callLines(t *testing.T, v any, path string) string {
	t.Helper()
	var out []string
	for _, c := range list(t, v, path) {
		m := c.(map[string]any)
		out = append(out, fmt.Sprint(m["id"], " ", m["batch"], " ", m["check_in"], " ", m["worked"], " ", m["did_not_work"], " ", m["to_repeat"], " ", m["moved_by"]))
	}
	return strings.Join(out, "; ")
}

func TestSaveCall(t *testing.T) {
	bare, data := dataClone(t)
	batchData(t, data)
	h, log := callServer(t, data, dec5)
	const route = "/api/batches/t05/check-ins/7d/calls"
	if got := (served{t, data}).ok(dec5, "/api/batches/t05/check-ins/7d/labels")["call_route"]; got != route {
		t.Errorf("step 2's call_route is %v, want %s", got, route)
	}

	d := digestOf(t, rawGet(t, h, "/api/batches/t05/check-ins/7d/labels"))
	code, saved := postCall(t, h, route, "application/json", callBody(`"worked": "The ticket queue drawing", "to_repeat": "Name the error first", "moved_by": "follows_per_view"`, d))
	if code != http.StatusCreated {
		t.Fatalf("saving a Call: %d %v", code, saved)
	}
	want(t, saved, "call.batch", "t05", "call.check_in", "7d", "call.made_on", "2026-12-05", "call.worked", "The ticket queue drawing",
		"call.moved_by", "follows_per_view", "call.route", "/api/batches/t05/check-ins/7d")
	if saved["call"].(map[string]any)["did_not_work"] != nil {
		t.Errorf("an unsaid field is null: %v", saved)
	}
	if b, _ := saved["backup"].(string); !strings.HasPrefix(b, `committed and pushed "call t05 7d" in `) {
		t.Errorf("backup says %q", saved["backup"])
	}

	t.Run("saving commits and pushes store.sql with the Call and the numbers shown", func(t *testing.T) {
		if got := gitOut(t, bare, "log", "-1", "--format=%s", "main"); got != "call t05 7d" {
			t.Fatalf("remote's last commit: %q\n%s", got, log)
		}
		dump, err := os.ReadFile(filepath.Join(data, store.DumpFile))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(dump), "INSERT INTO calls VALUES(1,'2026-12-05','t05','7d','The ticket queue drawing',NULL,'Name the error first',NULL,") {
			t.Fatalf("store.sql has no Call:\n%s", dump)
		}
		var posts, medians, labels int
		if err := openStore(t, data).QueryRow(`SELECT json_array_length(posts_shown), json_array_length(medians_shown), json_array_length(labels_shown) FROM calls WHERE id = 1`).Scan(&posts, &medians, &labels); err != nil {
			t.Fatal(err)
		}
		if posts != 7 || medians == 0 || labels == 0 {
			t.Errorf("numbers shown: %d posts, %d medians, %d label groups", posts, medians, labels)
		}
	})

	t.Run("home shows the last Call and drops the read from due now; the Piece lists its Batch's Calls", func(t *testing.T) {
		s := served{t, data}
		home := s.ok(dec5, "/api/home")
		want(t, home, "last_call.id", 1, "last_call.batch", "t05")
		for _, d := range list(t, home, "due_now") {
			if m := d.(map[string]any); m["batch"] == "t05" && m["check_in"] == "7d" {
				t.Errorf("t05 7d is still due after its Call: %v", m)
			}
		}
		want(t, list(t, s.ok(dec5, "/api/pieces/t05-R2"), "calls")[0].(map[string]any), "id", 1, "to_repeat", "Name the error first")
		want(t, list(t, s.ok(dec5, "/api/batches/t05/check-ins/7d/labels"), "calls")[0].(map[string]any), "id", 1)
	})

	t.Run("a restore from store.sql brings the Call back unchanged", func(t *testing.T) {
		before := fmt.Sprint(served{t, data}.ok(dec5, "/api/home")["last_call"])
		if err := os.Remove(filepath.Join(data, store.File)); err != nil {
			t.Fatal(err)
		}
		mustCa(t, dec5, "restore", "--data", data)
		if after := fmt.Sprint(served{t, data}.ok(dec5, "/api/home")["last_call"]); after != before {
			t.Errorf("after restore %s, before %s", after, before)
		}
	})
}

func TestCallKeepsTheNumbersShown(t *testing.T) {
	_, data := dataClone(t)
	batchData(t, data)
	h, _ := callServer(t, data, dec5)
	const read = "/api/batches/t05/check-ins/7d"

	step1, step2 := rawGet(t, h, read), rawGet(t, h, read+"/labels")
	if digestOf(t, step1) != digestOf(t, step2) {
		t.Errorf("the two steps of one read carry different digests: %s %s", step1["numbers_digest"], step2["numbers_digest"])
	}
	seen := digestOf(t, step1)

	t.Run("a read between the GET and the POST: 409, the numbers changed, nothing saved", func(t *testing.T) {
		mustCa(t, dec5, "read", "t05-R5", "youtube", "--comments", "7", "--at", "2026-12-02 18:30", "--data", data)
		code, body := postCall(t, h, read+"/calls", "application/json", callBody(`"worked": "x"`, seen))
		if msg := fmt.Sprint(body["error"]); code != http.StatusConflict || !strings.Contains(msg, "numbers changed") || !strings.Contains(msg, "reload") {
			t.Fatalf("%d %v", code, body)
		}
		if n := callCount(t, data); n != 0 {
			t.Fatalf("%d Calls saved", n)
		}
	})

	t.Run("no write between the GET and the POST: 201, and the stored numbers are the GET's bytes", func(t *testing.T) {
		step1, step2 := rawGet(t, h, read), rawGet(t, h, read+"/labels")
		if digestOf(t, step1) == seen {
			t.Fatalf("a new read left the digest at %s", seen)
		}
		code, body := postCall(t, h, read+"/calls", "application/json", callBody(`"worked": "x"`, digestOf(t, step2)))
		if code != http.StatusCreated {
			t.Fatalf("%d %v", code, body)
		}
		posts, medians, labels := shownRow(t, data, 1)
		for _, c := range []struct{ name, got, want string }{
			{"posts_shown", posts, compact(t, step1["posts"])},
			{"medians_shown", medians, compact(t, step1["medians"])},
			{"labels_shown", labels, compact(t, step2["groups"])},
		} {
			if c.got != c.want {
				t.Errorf("%s is not what the GET showed:\nstored %s\nshown  %s", c.name, c.got, c.want)
			}
		}
	})

	t.Run("a read that lands after the first check but before the write lock: 409, nothing saved", func(t *testing.T) {
		d := digestOf(t, rawGet(t, h, read))
		save := h.Save
		h.Save = func(batch, checkIn string, write func(*sql.DB) (int64, error)) (int64, string, error) {
			mustCa(t, dec5, "read", "t05-R5", "youtube", "--saves", "3", "--at", "2026-12-02 18:40", "--data", data)
			return save(batch, checkIn, write)
		}
		defer func() { h.Save = save }()
		code, body := postCall(t, h, read+"/calls", "application/json", callBody(`"worked": "y"`, d))
		if code != http.StatusConflict || !strings.Contains(fmt.Sprint(body["error"]), "numbers changed") {
			t.Fatalf("%d %v", code, body)
		}
		if n := callCount(t, data); n != 1 {
			t.Fatalf("%d Calls, want the one from before", n)
		}
	})

	t.Run("a POST with no digest is 400", func(t *testing.T) {
		if code, body := postCall(t, h, read+"/calls", "application/json", `{"worked": "x"}`); code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(body["error"]), "numbers_digest") {
			t.Errorf("%d %v", code, body)
		}
	})
}

func TestCallsAcrossBatchesAndCheckIns(t *testing.T) {
	_, data := dataClone(t)
	batchData(t, data)
	late := time.Date(2026, 12, 30, 17, 30, 45, 123456789, content.Pacific)
	h, _ := callServer(t, data, late)

	labels := map[string]string{}
	for i, c := range []struct{ batch, checkIn, fields string }{
		{"t05", "7d", `"worked": "The ticket queue drawing", "moved_by": "follows_per_view"`},
		{"t05", "28d", `"did_not_work": "The long opening", "moved_by": "views"`},
		{"t02", "7d", `"to_repeat": "Name the error first"`},
	} {
		read := "/api/batches/" + c.batch + "/check-ins/" + c.checkIn
		step1, step2 := rawGet(t, h, read), rawGet(t, h, read+"/labels")
		code, body := postCall(t, h, read+"/calls", "application/json", callBody(c.fields, digestOf(t, step2)))
		if code != http.StatusCreated {
			t.Fatalf("%s %s: %d %v", c.batch, c.checkIn, code, body)
		}
		want(t, body, "call.id", i+1, "call.made_on", "2026-12-30", "call.recorded_at", "2026-12-30T17:30:45-08:00")
		posts, medians, shown := shownRow(t, data, i+1)
		if posts != compact(t, step1["posts"]) || medians != compact(t, step1["medians"]) || shown != compact(t, step2["groups"]) {
			t.Errorf("%s %s: stored numbers differ from the GET:\n%s\n%s\n%s", c.batch, c.checkIn, posts, medians, shown)
		}
		labels[c.batch+" "+c.checkIn] = shown
	}
	if labels["t05 7d"] == labels["t05 28d"] {
		t.Fatalf("the 7d and 28d label groups are the same, so this test cannot tell them apart: %s", labels["t05 7d"])
	}

	t.Run("each row holds exactly what was said, on the Pacific day", func(t *testing.T) {
		rows, err := openStore(t, data).Query(`SELECT id, made_on, batch, check_in, COALESCE(worked, '-'), COALESCE(did_not_work, '-'), COALESCE(to_repeat, '-'), COALESCE(moved_by, '-'), recorded_at FROM calls ORDER BY id`)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		var got []string
		for rows.Next() {
			var f [9]string
			if err := rows.Scan(&f[0], &f[1], &f[2], &f[3], &f[4], &f[5], &f[6], &f[7], &f[8]); err != nil {
				t.Fatal(err)
			}
			got = append(got, strings.Join(f[:], "|"))
		}
		wantRows := []string{
			"1|2026-12-30|t05|7d|The ticket queue drawing|-|-|follows_per_view|2026-12-31T01:30:45.123456789Z",
			"2|2026-12-30|t05|28d|-|The long opening|-|views|2026-12-31T01:30:45.123456789Z",
			"3|2026-12-30|t02|7d|-|-|Name the error first|-|2026-12-31T01:30:45.123456789Z",
		}
		if strings.Join(got, "\n") != strings.Join(wantRows, "\n") {
			t.Errorf("calls rows:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(wantRows, "\n"))
		}
	})

	s := served{t, data}
	t.Run("home's last_call is the newest", func(t *testing.T) {
		want(t, s.ok(late, "/api/home"), "last_call.id", 3, "last_call.batch", "t02", "last_call.to_repeat", "Name the error first")
	})

	t.Run("a Piece lists its own Batch's Calls, newest first, with moved_by", func(t *testing.T) {
		for path, wantLines := range map[string]string{
			"/api/pieces/t05-R2":  "2 t05 28d <nil> The long opening <nil> views; 1 t05 7d The ticket queue drawing <nil> <nil> follows_per_view",
			"/api/pieces/t02-P01": "3 t02 7d <nil> <nil> Name the error first <nil>",
		} {
			if got := callLines(t, s.ok(late, path), "calls"); got != wantLines {
				t.Errorf("%s calls: %s, want %s", path, got, wantLines)
			}
		}
	})

	t.Run("the labels step lists only its own Batch and Check-in's Calls", func(t *testing.T) {
		for path, wantLines := range map[string]string{
			"/api/batches/t05/check-ins/7d/labels":  "1 t05 7d The ticket queue drawing <nil> <nil> follows_per_view",
			"/api/batches/t05/check-ins/28d/labels": "2 t05 28d <nil> The long opening <nil> views",
			"/api/batches/t02/check-ins/7d/labels":  "3 t02 7d <nil> <nil> Name the error first <nil>",
		} {
			if got := callLines(t, s.ok(late, path), "calls"); got != wantLines {
				t.Errorf("%s calls: %s, want %s", path, got, wantLines)
			}
		}
	})

	t.Run("no Calls is an empty list, never null", func(t *testing.T) {
		for _, path := range []string{"/api/batches/t02/check-ins/28d/labels", "/api/pieces/t03-Q1"} {
			if got := string(rawGet(t, h, path)["calls"]); compact(t, []byte(got)) != "[]" {
				t.Errorf("%s calls: %s", path, got)
			}
		}
	})
}

func TestServeMigratesAnOlderStore(t *testing.T) {
	_, data := dataClone(t)
	batchData(t, data)
	db, err := sql.Open("sqlite", "file:"+filepath.Join(data, store.File))
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`ALTER TABLE calls DROP COLUMN moved_by`, `ALTER TABLE calls DROP COLUMN posts_shown`,
		`ALTER TABLE calls DROP COLUMN medians_shown`, `ALTER TABLE calls DROP COLUMN labels_shown`,
		`DELETE FROM schema_migrations WHERE version = 202612020711`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/api/home", "/api/pieces/t05-R2", "/api/batches/t05/check-ins/7d/labels"} {
		if code, body := (served{t, data}).get(dec5, path); code != http.StatusInternalServerError {
			t.Fatalf("the seed is not the older store, or %s hides the error: %d %v", path, code, body)
		}
	}

	h, _ := callServer(t, data, dec5)
	s := served{t, data}
	if home := s.ok(dec5, "/api/home"); home["last_call"] != nil {
		t.Errorf("last_call: %v", home["last_call"])
	}
	for _, path := range []string{"/api/pieces/t05-R2", "/api/batches/t05/check-ins/7d/labels"} {
		if got := list(t, s.ok(dec5, path), "calls"); len(got) != 0 {
			t.Errorf("%s calls: %v", path, got)
		}
	}
	const read = "/api/batches/t05/check-ins/7d"
	if code, body := postCall(t, h, read+"/calls", "application/json", callBody(`"worked": "x"`, digestOf(t, rawGet(t, h, read)))); code != http.StatusCreated {
		t.Fatalf("a Call on the migrated store: %d %v", code, body)
	}
}

func TestSaveCallRefuses(t *testing.T) {
	data := batchData(t, t.TempDir())
	h, _ := callServer(t, data, dec5)
	const route = "/api/batches/t05/check-ins/7d/calls"
	d := digestOf(t, rawGet(t, h, "/api/batches/t05/check-ins/7d"))
	t08 := digestOf(t, rawGet(t, h, "/api/batches/t08/check-ins/7d"))
	for _, c := range []struct {
		name, method, path, contentType, body string
		code                                  int
		says                                  string
	}{
		{"a form post, which another site could send", http.MethodPost, route, "text/plain", callBody(`"worked": "x"`, d), http.StatusUnsupportedMediaType, "application/json"},
		{"a Call that says nothing", http.MethodPost, route, "application/json", callBody(`"worked": "  "`, d), http.StatusBadRequest, "what worked"},
		{"an unknown field", http.MethodPost, route, "application/json", callBody(`"worked": "x", "advice": "y"`, d), http.StatusBadRequest, "advice"},
		{"a moved_by that is no metric", http.MethodPost, route, "application/json", callBody(`"worked": "x", "moved_by": "vibes"`, d), http.StatusBadRequest, "vibes"},
		{"trailing text after the Call", http.MethodPost, route, "application/json", callBody(`"worked": "x"`, d) + " trailing garbage", http.StatusBadRequest, "one JSON object"},
		{"a second object after the Call", http.MethodPost, route, "application/json", callBody(`"worked": "x"`, d) + `{"advice": "y"}`, http.StatusBadRequest, "one JSON object"},
		{"a body over 64 KB", http.MethodPost, route, "application/json", callBody(`"worked": "`+strings.Repeat("a", 64<<10)+`"`, d), http.StatusBadRequest, "too large"},
		{"an unknown Batch", http.MethodPost, "/api/batches/nope/check-ins/7d/calls", "application/json", callBody(`"worked": "x"`, d), http.StatusNotFound, "nope"},
		{"a read not due yet", http.MethodPost, "/api/batches/t05/check-ins/28d/calls", "application/json", callBody(`"worked": "x"`, d), http.StatusConflict, "not due yet"},
		{"a Batch with no publish time", http.MethodPost, "/api/batches/t08/check-ins/7d/calls", "application/json", callBody(`"worked": "x"`, t08), http.StatusConflict, "not due yet"},
		{"a digest from another read", http.MethodPost, route, "application/json", callBody(`"worked": "x"`, t08), http.StatusConflict, "numbers changed"},
		{"a GET with a Call as its body", http.MethodGet, route, "application/json", callBody(`"worked": "x"`, d), http.StatusNotFound, "no screen"},
	} {
		if code, body := sendCall(t, h, c.method, c.path, c.contentType, c.body); code != c.code || !strings.Contains(fmt.Sprint(body["error"]), c.says) {
			t.Errorf("%s: %d %v, want %d saying %q", c.name, code, body, c.code, c.says)
		}
	}
	if n := callCount(t, data); n != 0 {
		t.Fatalf("a refused Call was saved: %d", n)
	}
	if code, body := postCall(t, h, route, "application/json", callBody(`"to_repeat": "`+strings.Repeat("a", 60<<10)+`"`, d)); code != http.StatusCreated {
		t.Fatalf("a to_repeat-only Call under 64 KB: %d %v", code, body)
	}
}

func TestSaveCallWithoutAStore(t *testing.T) {
	data := t.TempDir()
	h := page.Handler(data, func() time.Time { return dec5 })
	h.Save = saveCall(data, false, &printer{w: io.Discard})
	code, body := postCall(t, h, "/api/batches/t05/check-ins/7d/calls", "application/json", callBody(`"worked": "x"`, "0"))
	if code != http.StatusServiceUnavailable || !strings.Contains(fmt.Sprint(body["error"]), "ca restore") {
		t.Fatalf("%d %v", code, body)
	}
	if _, err := os.Stat(filepath.Join(data, store.File)); err == nil {
		t.Fatal("a refused Call made a store")
	}
}

func TestSaveCallBackup(t *testing.T) {
	const read = "/api/batches/t05/check-ins/7d"

	t.Run("--no-push commits the Call but does not push it", func(t *testing.T) {
		bare, data := dataClone(t)
		batchData(t, data)
		pushed := gitOut(t, bare, "rev-parse", "main")
		h, _ := startServe(t, data, dec5, "--no-push")
		code, body := postCall(t, h, read+"/calls", "application/json", callBody(`"worked": "x"`, digestOf(t, rawGet(t, h, read))))
		if code != http.StatusCreated {
			t.Fatalf("%d %v", code, body)
		}
		if b, _ := body["backup"].(string); !strings.HasPrefix(b, `committed "call t05 7d" in `) || !strings.HasSuffix(b, "not pushed") {
			t.Errorf("backup says %q", body["backup"])
		}
		if got := gitOut(t, data, "log", "-1", "--format=%s"); got != "call t05 7d" {
			t.Errorf("local last commit: %q", got)
		}
		if got := gitOut(t, bare, "rev-parse", "main"); got != pushed {
			t.Errorf("--no-push pushed: remote main moved to %s", got)
		}
	})

	t.Run("a failed commit is no 201", func(t *testing.T) {
		_, data := dataClone(t)
		batchData(t, data)
		gitOut(t, data, "checkout", "--detach", "-q")
		h, _ := callServer(t, data, dec5)
		code, body := postCall(t, h, read+"/calls", "application/json", callBody(`"worked": "x"`, digestOf(t, rawGet(t, h, read))))
		if code != http.StatusInternalServerError || !strings.Contains(fmt.Sprint(body["error"]), "call 1 is in "+store.File) {
			t.Fatalf("%d %v", code, body)
		}
	})
}

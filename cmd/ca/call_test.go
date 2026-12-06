package main

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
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

func digests(t *testing.T, h http.Handler, read string) [2]string {
	t.Helper()
	return [2]string{digestOf(t, rawGet(t, h, read)), digestOf(t, rawGet(t, h, read+"/labels"))}
}

func callBody(fields string, d [2]string) string {
	return fmt.Sprintf(`{%s, "step1_digest": %q, "step2_digest": %q}`, fields, d[0], d[1])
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

func shownRow(t *testing.T, data string, id int) (posts, medians, checkout, labels string) {
	t.Helper()
	posts, medians, checkout, labels, _ = shownRowWithPrevious(t, data, id)
	return posts, medians, checkout, labels
}

func shownRowWithPrevious(t *testing.T, data string, id int) (posts, medians, checkout, labels, previous string) {
	t.Helper()
	if err := openStore(t, data).QueryRow(`SELECT posts_shown, medians_shown, checkout_shown, labels_shown, COALESCE(json_quote(previous_batch), 'null') FROM calls WHERE id = ?`, id).Scan(&posts, &medians, &checkout, &labels, &previous); err != nil {
		t.Fatal(err)
	}
	return posts, medians, checkout, labels, previous
}

func sameAsShown(t *testing.T, data string, id int, step1, step2 map[string]json.RawMessage) {
	t.Helper()
	posts, medians, checkout, labels, previous := shownRowWithPrevious(t, data, id)
	for _, c := range []struct{ name, got, want string }{
		{"previous_batch", previous, compact(t, step1["previous_batch"])},
		{"posts_shown", posts, compact(t, step1["posts"])},
		{"medians_shown", medians, compact(t, step1["medians"])},
		{"checkout_shown", checkout, compact(t, step1["checkout_visits"])},
		{"labels_shown", labels, compact(t, step2["groups"])},
	} {
		if c.got != c.want {
			t.Errorf("call %d: %s is not what the GET showed:\nstored %s\nshown  %s", id, c.name, c.got, c.want)
		}
	}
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

	d := digests(t, h, "/api/batches/t05/check-ins/7d")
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

func batchDataWithoutCheckout(t *testing.T, data string) string {
	t.Helper()
	apr := time.Date(2026, 4, 20, 9, 0, 0, 0, content.Pacific)
	mustCa(t, apr, "import-sheet", "../../testdata/t02-sheet.csv", "--batch", "t02", "--data", data)
	mustCa(t, apr, "import-sheet", "../../testdata/t03-sheet.csv", "--batch", "t03", "--data", data)
	mustCa(t, dec5, "import-sheet", "../../testdata/t05-sheet.csv", "--batch", "t05", "--data", data)
	mustCa(t, dec5, "register", "../../testdata/t05", "--data", data)
	return data
}

func refused(t *testing.T, h http.Handler, data, path string, d [2]string, says string) {
	t.Helper()
	before := callCount(t, data)
	code, body := postCall(t, h, path, "application/json", callBody(`"worked": "x"`, d))
	if msg := fmt.Sprint(body["error"]); code != http.StatusConflict || !strings.Contains(msg, says) {
		t.Fatalf("%d %v, want 409 saying %q", code, body, says)
	}
	if n := callCount(t, data); n != before {
		t.Fatalf("a refused Call was saved: %d Calls, %d before", n, before)
	}
}

func TestCallKeepsTheNumbersShown(t *testing.T) {
	_, data := dataClone(t)
	batchData(t, data)
	h, _ := callServer(t, data, dec5)
	const read = "/api/batches/t05/check-ins/7d"

	t.Run("a read between step 1 and step 2: 409", func(t *testing.T) {
		step1 := digestOf(t, rawGet(t, h, read))
		mustCa(t, dec5, "read", "t05-R5", "youtube", "--saves", "4", "--at", "2026-12-02 18:20", "--data", data)
		step2 := digestOf(t, rawGet(t, h, read+"/labels"))
		refused(t, h, data, read+"/calls", [2]string{step1, step2}, "step 1")
	})

	t.Run("a read between the GET and the POST: 409, the numbers changed, nothing saved", func(t *testing.T) {
		seen := digests(t, h, read)
		mustCa(t, dec5, "read", "t05-R5", "youtube", "--comments", "7", "--at", "2026-12-02 18:30", "--data", data)
		refused(t, h, data, read+"/calls", seen, "reload")
		if now := digests(t, h, read); now[0] == seen[0] {
			t.Fatalf("a new read left step 1's digest at %s", seen[0])
		}
	})

	t.Run("no write between the GET and the POST: 201, and the stored numbers are the GET's bytes", func(t *testing.T) {
		step1, step2 := rawGet(t, h, read), rawGet(t, h, read+"/labels")
		code, body := postCall(t, h, read+"/calls", "application/json", callBody(`"worked": "x"`, [2]string{digestOf(t, step1), digestOf(t, step2)}))
		if code != http.StatusCreated {
			t.Fatalf("%d %v", code, body)
		}
		sameAsShown(t, data, 1, step1, step2)
	})

	t.Run("a read that lands after the first check but before the write lock: 409, nothing saved", func(t *testing.T) {
		d := digests(t, h, read)
		save := h.Save
		h.Save = func(batch, checkIn string, write func(*sql.DB) (int64, error)) (int64, string, error) {
			mustCa(t, dec5, "read", "t05-R5", "youtube", "--shares", "2", "--at", "2026-12-02 18:40", "--data", data)
			return save(batch, checkIn, write)
		}
		defer func() { h.Save = save }()
		refused(t, h, data, read+"/calls", d, "numbers changed")
	})

	t.Run("a POST without both digests is 400", func(t *testing.T) {
		d := digests(t, h, read)
		for _, body := range []string{`{"worked": "x"}`, fmt.Sprintf(`{"worked": "x", "step1_digest": %q}`, d[0]), fmt.Sprintf(`{"worked": "x", "step2_digest": %q}`, d[1])} {
			if code, got := postCall(t, h, read+"/calls", "application/json", body); code != http.StatusBadRequest || !strings.Contains(fmt.Sprint(got["error"]), "step1_digest and step2_digest") {
				t.Errorf("%s: %d %v", body, code, got)
			}
		}
	})

	t.Run("only the clock moving within the Check-in keeps both digests, and the same digests save twice", func(t *testing.T) {
		d := digests(t, h, read)
		later, _ := callServer(t, data, dec5.Add(90*time.Minute+17*time.Second))
		for i := 0; i < 2; i++ {
			if code, body := postCall(t, later, read+"/calls", "application/json", callBody(`"worked": "later"`, d)); code != http.StatusCreated {
				t.Fatalf("POST %d: %d %v", i+1, code, body)
			}
		}
	})
}

func TestDigestCoversEachPartShown(t *testing.T) {
	_, data := dataClone(t)
	batchDataWithoutCheckout(t, data)
	h, _ := callServer(t, data, dec5)
	const read = "/api/batches/t05/check-ins/7d"
	for _, c := range []struct {
		part, changes string
		step          int
		change        func()
	}{
		{"posts", "posts", 0, func() {
			mustCa(t, dec5, "read", "t05-R6", "tiktok", "--views", "2500", "--at", "2026-12-02 19:30", "--data", data)
		}},
		{"medians", "medians", 0, func() {
			mustCa(t, dec5, "read", "t03-Q3", "tiktok", "--views", "1000", "--at", "2026-03-29 18:30", "--data", data)
		}},
		{"checkout visits", "checkout_visits", 0, func() {
			mustCa(t, dec5, "pass", "--checkout-fake", checkoutFake+"vercel", "--data", data)
		}},
		{"label groups", "groups", 1, func() {
			registerT05(t, dec5.Add(time.Hour), data, func(s string) string {
				return strings.Replace(s, `"topic": "ci-cd-and-git"`, `"topic": "containers-kubernetes-linux"`, 1)
			})
		}},
	} {
		t.Run(c.part, func(t *testing.T) {
			step := []string{read, read + "/labels"}[c.step]
			before, d := rawGet(t, h, step), digests(t, h, read)
			c.change()
			after := rawGet(t, h, step)
			for k := range after {
				if changed := string(before[k]) != string(after[k]); changed != (k == c.changes || k == "numbers_digest") && k != "as_of" {
					t.Fatalf("the change to %s also changed %s, or did not change %s, so this case does not test %s alone (%s changed: %v)", c.changes, k, c.changes, c.part, k, changed)
				}
			}
			refused(t, h, data, read+"/calls", d, "numbers changed")
		})
	}
	t.Run("the checkout visits shown are stored", func(t *testing.T) {
		step1, step2 := rawGet(t, h, read), rawGet(t, h, read+"/labels")
		if code, body := postCall(t, h, read+"/calls", "application/json", callBody(`"worked": "x"`, [2]string{digestOf(t, step1), digestOf(t, step2)})); code != http.StatusCreated {
			t.Fatalf("%d %v", code, body)
		}
		sameAsShown(t, data, 1, step1, step2)
		if !strings.Contains(string(step1["checkout_visits"]), `"visitors": 53`) {
			t.Errorf("checkout visits shown: %s", step1["checkout_visits"])
		}
	})
}

func TestCallsAcrossBatchesAndCheckIns(t *testing.T) {
	_, data := dataClone(t)
	batchData(t, data)
	late := time.Date(2026, 12, 30, 17, 30, 45, 123456789, content.Pacific)
	mustCa(t, late, "read", "t05-R1", "tiktok", "--views", "9000", "--at", "2026-12-22 09:00", "--data", data)
	h, _ := callServer(t, data, late)

	labels := map[string]string{}
	for i, c := range []struct{ batch, checkIn, fields string }{
		{"t05", "7d", `"worked": "The ticket queue drawing", "moved_by": "follows_per_view"`},
		{"t05", "28d", `"did_not_work": "The long opening", "moved_by": "views"`},
		{"t02", "7d", `"to_repeat": "Name the error first"`},
	} {
		read := "/api/batches/" + c.batch + "/check-ins/" + c.checkIn
		step1, step2 := rawGet(t, h, read), rawGet(t, h, read+"/labels")
		code, body := postCall(t, h, read+"/calls", "application/json", callBody(c.fields, [2]string{digestOf(t, step1), digestOf(t, step2)}))
		if code != http.StatusCreated {
			t.Fatalf("%s %s: %d %v", c.batch, c.checkIn, code, body)
		}
		want(t, body, "call.id", i+1, "call.made_on", "2026-12-30", "call.recorded_at", "2026-12-30T17:30:45-08:00")
		sameAsShown(t, data, i+1, step1, step2)
		_, _, _, shown := shownRow(t, data, i+1)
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

func olderStore(t *testing.T, data string) {
	t.Helper()
	for _, stmt := range []string{
		`ALTER TABLE calls DROP COLUMN moved_by`, `ALTER TABLE calls DROP COLUMN posts_shown`,
		`ALTER TABLE calls DROP COLUMN medians_shown`, `ALTER TABLE calls DROP COLUMN labels_shown`,
		`ALTER TABLE calls DROP COLUMN checkout_shown`, `ALTER TABLE calls DROP COLUMN previous_batch`,
		`DELETE FROM schema_migrations WHERE version = 202612020711`,
	} {
		if err := sqlExec(t, data, stmt); err != nil {
			t.Fatalf("%s: %v", stmt, err)
		}
	}
}

func TestServeMigratesAnOlderStore(t *testing.T) {
	_, data := dataClone(t)
	batchData(t, data)
	olderStore(t, data)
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
	if code, body := postCall(t, h, read+"/calls", "application/json", callBody(`"worked": "x"`, digests(t, h, read))); code != http.StatusCreated {
		t.Fatalf("a Call on the migrated store: %d %v", code, body)
	}
}

func TestSaveCallRefuses(t *testing.T) {
	data := batchData(t, t.TempDir())
	h, _ := callServer(t, data, dec5)
	const route = "/api/batches/t05/check-ins/7d/calls"
	d := digests(t, h, "/api/batches/t05/check-ins/7d")
	t08 := digests(t, h, "/api/batches/t08/check-ins/7d")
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
	code, body := postCall(t, h, "/api/batches/t05/check-ins/7d/calls", "application/json", callBody(`"worked": "x"`, [2]string{"0", "0"}))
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
		code, body := postCall(t, h, read+"/calls", "application/json", callBody(`"worked": "x"`, digests(t, h, read)))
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
		code, body := postCall(t, h, read+"/calls", "application/json", callBody(`"worked": "x"`, digests(t, h, read)))
		if code != http.StatusInternalServerError || !strings.Contains(fmt.Sprint(body["error"]), "call 1 is in "+store.File) {
			t.Fatalf("%d %v", code, body)
		}
	})
}

func serveFails(t *testing.T, data string) error {
	t.Helper()
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	_, ln, err := prepareServe(fs, &data, []string{"--port", "0"}, &printer{w: io.Discard}, func() time.Time { return dec5 })
	if err == nil {
		_ = ln.Close()
	}
	return err
}

func TestServeStart(t *testing.T) {
	t.Run("an empty folder: refused, and no store.sqlite is made", func(t *testing.T) {
		data := t.TempDir()
		if err := serveFails(t, data); err == nil || !strings.Contains(err.Error(), "ca restore") {
			t.Fatalf("serve started on an empty folder: %v", err)
		}
		if _, err := os.Stat(filepath.Join(data, store.File)); err == nil {
			t.Fatal("serve made a store")
		}
	})

	for _, c := range []struct {
		name, sql string
		says      []string
	}{
		{"a 0-byte store.sqlite", "", []string{"ca restore --force", "ca rebuild"}},
		{"a store built from data/raw/ before migrations", "CREATE TABLE posts (id TEXT)", []string{"built from data/raw/", "ca rebuild once"}},
		{"a store whose schema_migrations has no versions", "CREATE TABLE schema_migrations (x TEXT)", []string{"no such column: version"}},
	} {
		t.Run(c.name+": refused with a hint, and store.sqlite is left as it was", func(t *testing.T) {
			data := batchData(t, t.TempDir())
			file := filepath.Join(data, store.File)
			if err := os.Remove(file); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(file, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if c.sql != "" {
				if err := sqlExec(t, data, c.sql); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			err = serveFails(t, data)
			for _, says := range c.says {
				if err == nil || !strings.Contains(err.Error(), says) {
					t.Fatalf("serve started, or gave no %q hint: %v", says, err)
				}
			}
			if after, err := os.ReadFile(file); err != nil || !bytes.Equal(after, before) {
				t.Fatalf("serve changed store.sqlite: %d bytes before, %d after (%v)", len(before), len(after), err)
			}
			if c.sql == "" {
				mustCa(t, dec5, "restore", "--force", "--data", data)
				if err := serveFails(t, data); err != nil {
					t.Fatalf("serve after ca restore: %v", err)
				}
			}
		})
	}

	t.Run("a store with a migration this ca does not know: refused", func(t *testing.T) {
		data := batchData(t, t.TempDir())
		if err := sqlExec(t, data, `INSERT INTO schema_migrations (version, applied_at) VALUES (209901010000, '2099-01-01T00:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		if err := serveFails(t, data); err == nil || !strings.Contains(err.Error(), "update ca") {
			t.Fatalf("serve started on a newer store: %v", err)
		}
	})

	t.Run("a pass holds the lock on a current store: serve starts", func(t *testing.T) {
		data := batchData(t, t.TempDir())
		if err := locked(data, "pass", func() error { return serveFails(t, data) }); err != nil {
			t.Fatalf("serve did not start beside a pass: %v", err)
		}
	})

	t.Run("a pass holds the lock on a store that needs a migration: serve waits for it", func(t *testing.T) {
		data := batchData(t, t.TempDir())
		olderStore(t, data)
		if err := locked(data, "pass", func() error { return serveFails(t, data) }); err == nil || !strings.Contains(err.Error(), "is writing") {
			t.Fatalf("serve migrated while a pass held the lock: %v", err)
		}
		if err := serveFails(t, data); err != nil {
			t.Fatalf("serve after the pass: %v", err)
		}
	})
}

func TestSaveCallWhileAPassWrites(t *testing.T) {
	data := batchData(t, t.TempDir())
	h, _ := callServer(t, data, dec5)
	const read = "/api/batches/t05/check-ins/7d"
	d := digests(t, h, read)
	err := locked(data, "pass", func() error {
		for _, c := range []struct {
			name, path string
			d          [2]string
			code       int
			says       string
		}{
			{"stale numbers", read + "/calls", [2]string{"0", "0"}, http.StatusConflict, "numbers changed"},
			{"an unknown Batch", "/api/batches/nope/check-ins/7d/calls", d, http.StatusNotFound, "nope"},
			{"a read not due yet", "/api/batches/t05/check-ins/28d/calls", d, http.StatusConflict, "not due yet"},
			{"a good Call", read + "/calls", d, http.StatusServiceUnavailable, "is writing"},
		} {
			if code, body := postCall(t, h, c.path, "application/json", callBody(`"worked": "x"`, c.d)); code != c.code || !strings.Contains(fmt.Sprint(body["error"]), c.says) {
				t.Errorf("%s: %d %v, want %d saying %q", c.name, code, body, c.code, c.says)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := callCount(t, data); n != 0 {
		t.Fatalf("%d Calls saved", n)
	}
}

func screenDigest(t *testing.T, h http.Handler, path string) (got, want string) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = "127.0.0.1:8047"
	h.ServeHTTP(rec, req)
	var read map[string]json.RawMessage
	if err := json.Unmarshal(rec.Body.Bytes(), &read); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %v %s", path, rec.Code, err, rec.Body)
	}
	got = digestOf(t, read)
	body := compact(t, rec.Body.Bytes())
	for _, r := range [][2]string{
		{`"as_of":` + compact(t, read["as_of"]), `"as_of":null`},
		{`"numbers_digest":"` + got + `"`, `"numbers_digest":""`},
		{`"calls":[]`, `"calls":null`},
	} {
		if r[0] == `"calls":[]` && read["calls"] == nil {
			continue
		}
		if strings.Count(body, r[0]) != 1 {
			t.Fatalf("%s: %s is not in the screen once", path, r[0])
		}
		body = strings.Replace(body, r[0], r[1], 1)
	}
	sum := sha256.Sum256([]byte(body))
	return got, hex.EncodeToString(sum[:])
}

func TestDigestIsTheScreenShown(t *testing.T) {
	data := batchData(t, t.TempDir())
	h, _ := callServer(t, data, dec5)
	for _, path := range []string{"/api/batches/t05/check-ins/7d", "/api/batches/t05/check-ins/7d/labels", "/api/batches/t02/check-ins/28d", "/api/batches/t02/check-ins/28d/labels"} {
		if got, want := screenDigest(t, h, path); got != want {
			t.Errorf("%s: numbers_digest %s is not the sha256 of the screen without as_of and the Calls listed, %s", path, got, want)
		}
	}
}

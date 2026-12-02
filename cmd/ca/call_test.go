package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/page"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

func postCall(t *testing.T, h http.Handler, path, contentType, body string) (int, map[string]any) {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Host = "127.0.0.1:8047"
	req.Header.Set("Content-Type", contentType)
	h.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s: %v\n%s", path, err, rec.Body)
	}
	return rec.Code, out
}

func callServer(t *testing.T, data string, at time.Time) (*page.Server, *bytes.Buffer) {
	t.Helper()
	var log bytes.Buffer
	h := page.Handler(data, func() time.Time { return at })
	h.Save = saveCall(data, true, &printer{w: &log})
	return h, &log
}

func TestSaveCall(t *testing.T) {
	bare, data := dataClone(t)
	batchData(t, data)
	h, log := callServer(t, data, dec5)
	const route = "/api/batches/t05/check-ins/7d/calls"
	if got := (served{t, data}).ok(dec5, "/api/batches/t05/check-ins/7d/labels")["call_route"]; got != route {
		t.Errorf("step 2's call_route is %v, want %s", got, route)
	}

	code, saved := postCall(t, h, route, "application/json", `{"worked": "The ticket queue drawing", "to_repeat": "Name the error first", "moved_by": "follows_per_view"}`)
	if code != http.StatusCreated {
		t.Fatalf("saving a Call: %d %v", code, saved)
	}
	want(t, saved, "call.batch", "t05", "call.check_in", "7d", "call.made_on", "2026-12-05", "call.worked", "The ticket queue drawing",
		"call.moved_by", "follows_per_view", "call.route", "/api/batches/t05/check-ins/7d")
	if saved["call"].(map[string]any)["did_not_work"] != nil {
		t.Errorf("an unsaid field is null: %v", saved)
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
		db, err := store.Open(data)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = db.Close() }()
		var posts, medians, labels int
		if err := db.QueryRow(`SELECT json_array_length(posts_shown), json_array_length(medians_shown), json_array_length(labels_shown) FROM calls WHERE id = 1`).Scan(&posts, &medians, &labels); err != nil {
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

func TestSaveCallRefuses(t *testing.T) {
	data := batchData(t, t.TempDir())
	h, _ := callServer(t, data, dec5)
	const route = "/api/batches/t05/check-ins/7d/calls"
	for _, c := range []struct {
		name, path, contentType, body string
		code                          int
	}{
		{"a form post, which another site could send", route, "text/plain", `{"worked": "x"}`, http.StatusUnsupportedMediaType},
		{"a Call that says nothing", route, "application/json", `{"worked": "  "}`, http.StatusBadRequest},
		{"an unknown field", route, "application/json", `{"worked": "x", "advice": "y"}`, http.StatusBadRequest},
		{"a moved_by that is no metric", route, "application/json", `{"worked": "x", "moved_by": "vibes"}`, http.StatusBadRequest},
		{"an unknown Batch", "/api/batches/nope/check-ins/7d/calls", "application/json", `{"worked": "x"}`, http.StatusNotFound},
		{"a read not due yet", "/api/batches/t05/check-ins/28d/calls", "application/json", `{"worked": "x"}`, http.StatusConflict},
	} {
		if code, body := postCall(t, h, c.path, c.contentType, c.body); code != c.code {
			t.Errorf("%s: %d %v, want %d", c.name, code, body, c.code)
		}
	}
	db, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM calls`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused Call was saved: %d %v", n, err)
	}
}

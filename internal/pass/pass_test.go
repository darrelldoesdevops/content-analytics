package pass_test

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/fake"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/raw"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
)

var passTime = time.Date(2026, 1, 13, 18, 0, 0, 0, content.Pacific)

func clock(t time.Time) func() time.Time { return func() time.Time { return t } }

func sheetData(t *testing.T) string {
	t.Helper()
	data := t.TempDir()
	if _, _, err := raw.ImportSheet(data, "../../testdata/t01-sheet.csv", "t01", passTime.AddDate(0, 0, -8)); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Rebuild(data); err != nil {
		t.Fatal(err)
	}
	return data
}

func withStore(t *testing.T, data string) *sql.DB {
	t.Helper()
	db, err := store.OpenRecord(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func runPass(t *testing.T, data string, collectors []pass.Collector, now func() time.Time) (pass.Result, error) {
	t.Helper()
	db, err := store.OpenRecord(data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	return pass.Run(db, data, collectors, now)
}

func loadSet(t *testing.T, data string) (raw.Set, error) {
	t.Helper()
	return store.LoadSet(withStore(t, data))
}

func runRecord(t *testing.T, data string, day time.Time) runs.Record {
	t.Helper()
	r, ok, err := store.RunRecord(withStore(t, data), day)
	if err != nil || !ok {
		t.Fatalf("no run record for %s: %v", runs.Day(day), err)
	}
	return r
}

func fakeCollector(t *testing.T, dir string) pass.Collector {
	t.Helper()
	c, err := fake.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type expired struct{ listed bool }

func (e *expired) Source() string                { return "tiktok" }
func (e *expired) Platforms() []content.Platform { return []content.Platform{content.TikTok} }
func (e *expired) List(time.Time) (pass.Response, error) {
	e.listed = true
	return pass.Response{}, pass.Skip("expired login")
}
func (e *expired) Read(time.Time, []pass.Due) (pass.Response, error) {
	return pass.Response{}, errors.New("read after a skipped list")
}

func source(r runs.Record, name string) runs.Source {
	for _, s := range r.Sources {
		if s.Source == name {
			return s
		}
	}
	return runs.Source{}
}

func TestRun(t *testing.T) {
	t.Run("reads only the due Posts and records the pass", func(t *testing.T) {
		data := sheetData(t)
		res, err := runPass(t, data, []pass.Collector{fakeCollector(t, "../../testdata/pass/fake")}, clock(passTime))
		if err != nil {
			t.Fatal(err)
		}
		if res.Short {
			t.Fatal("the first pass of the day is short")
		}
		s := source(res.Record, "fake")
		if s.Status != runs.Read || s.Listed != 6 || s.LastReadOn != "2026-01-13" {
			t.Fatalf("fake source %+v", s)
		}
		var due []string
		for _, d := range s.Due {
			due = append(due, d.Post+" "+d.CheckIn)
		}
		slices.Sort(due)
		want := []string{"t01-A1-tiktok 7d", "t01-A1-youtube 7d", "t01-A2-tiktok 7d", "t01-A2-youtube 7d", "youtubeytb1-youtube 24h"}
		if fmt.Sprint(due) != fmt.Sprint(want) {
			t.Fatalf("due %v\nwant %v", due, want)
		}
		if fmt.Sprint(s.NewPosts) != "[instagramigc1-instagram youtubeytb1-youtube]" {
			t.Fatalf("new posts %v", s.NewPosts)
		}
		if len(s.Archived) != 2 || !strings.HasPrefix(s.Archived[0], "raw/fake/2026-01-13/") {
			t.Fatalf("raw reads %v", s.Archived)
		}
		if fmt.Sprint(res.Paths) != fmt.Sprint(s.Archived) || len(res.Paths) != 2 || res.Summary.Posts != 8 {
			t.Fatalf("paths %v, summary %+v", res.Paths, res.Summary)
		}
		if got := runRecord(t, data, passTime); len(got.Sources) != 1 || got.Sources[0].Listed != 6 {
			t.Fatalf("the store's run record %+v", got)
		}

		set, err := loadSet(t, data)
		if err != nil {
			t.Fatal(err)
		}
		read := map[content.PostID]float64{}
		for _, r := range set.Reads {
			if strings.HasPrefix(r.Path, "raw/fake/") {
				v, _ := r.Numbers.Get("views")
				read[r.Post] = v
			}
		}
		wantRead := map[content.PostID]float64{"t01-A1-tiktok": 9400, "t01-A1-youtube": 3100, "t01-A2-tiktok": 5200, "t01-A2-youtube": 2700, "youtubeytb1-youtube": 800}
		if fmt.Sprint(read) != fmt.Sprint(wantRead) {
			t.Fatalf("read %v\nwant %v", read, wantRead)
		}
		if len(set.Totals) != 2 {
			t.Fatalf("account totals %+v", set.Totals)
		}
	})

	t.Run("a second pass the same day does nothing", func(t *testing.T) {
		data := sheetData(t)
		c := fakeCollector(t, "../../testdata/pass/fake")
		if _, err := runPass(t, data, []pass.Collector{c}, clock(passTime)); err != nil {
			t.Fatal(err)
		}
		before, _ := filepath.Glob(filepath.Join(data, "raw", "fake", "*", "*"))
		res, err := runPass(t, data, []pass.Collector{c}, clock(passTime.Add(3*time.Hour)))
		if err != nil {
			t.Fatal(err)
		}
		after, _ := filepath.Glob(filepath.Join(data, "raw", "fake", "*", "*"))
		if !res.Short || res.Record.Date != "2026-01-13" || len(res.Paths) != 0 || len(after) != len(before) {
			t.Fatalf("second pass: short=%v paths=%v, raw files %d then %d", res.Short, res.Paths, len(before), len(after))
		}
	})

	t.Run("a skipped source keeps its reason and the others still read", func(t *testing.T) {
		data := sheetData(t)
		earlier := runs.Record{Date: "2026-01-10", StartedAt: passTime, FinishedAt: passTime, Sources: []runs.Source{{Source: "tiktok", Status: runs.Read, LastReadOn: "2026-01-10"}}}
		if _, err := store.Write(withStore(t, data), store.Change{Run: &earlier}, passTime); err != nil {
			t.Fatal(err)
		}
		skipper := &expired{}
		res, err := runPass(t, data, []pass.Collector{skipper, fakeCollector(t, "../../testdata/pass/fake")}, clock(passTime))
		if err != nil {
			t.Fatal(err)
		}
		tt := source(res.Record, "tiktok")
		if !skipper.listed || tt.Status != runs.Skipped || tt.Reason != "expired login" || tt.LastReadOn != "2026-01-10" {
			t.Fatalf("tiktok %+v", tt)
		}
		if n, ok := tt.DaysUnread(res.Record.Date); !ok || n != 3 {
			t.Fatalf("days unread %d %v, want 3", n, ok)
		}
		if f := source(res.Record, "fake"); f.Status != runs.Read || len(f.Archived) != 2 {
			t.Fatalf("fake %+v", f)
		}
	})

	t.Run("a fixture that says skip is skipped", func(t *testing.T) {
		data := sheetData(t)
		res, err := runPass(t, data, []pass.Collector{fakeCollector(t, "../../testdata/pass/fake-expired")}, clock(passTime))
		if err != nil {
			t.Fatal(err)
		}
		if s := source(res.Record, "fake"); s.Status != runs.Skipped || s.Reason != "expired login" || s.LastReadOn != "" {
			t.Fatalf("fake %+v", s)
		}
		if _, err := os.Stat(filepath.Join(data, "raw", "fake")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("a skipped source wrote Raw reads: %v", err)
		}
	})

	t.Run("a later slot reads a 24h Check-in that would close before tomorrow's first slot", func(t *testing.T) {
		fixture := t.TempDir()
		writeFixture(t, fixture, `{"posts":[{"platform":"youtube","id":"s1","url":"https://example.com/youtube/s1","published_at":"2026-01-11T08:00:00-08:00"}],
			"numbers":{"https://example.com/youtube/s1":{"views":640}},"account_totals":[]}`)
		mon7 := time.Date(2026, 1, 12, 7, 0, 0, 0, content.Pacific)
		tue9 := time.Date(2026, 1, 13, 9, 0, 0, 0, content.Pacific)
		views24h := func(t *testing.T, data string) bool {
			t.Helper()
			set, err := loadSet(t, data)
			if err != nil {
				t.Fatal(err)
			}
			return len(pass.DueReads(set, content.Platforms, mon7.Add(2*time.Hour))) == 0
		}

		missed := t.TempDir()
		for _, at := range []time.Time{mon7, tue9} {
			if _, err := runPass(t, missed, []pass.Collector{fakeCollector(t, fixture)}, clock(at)); err != nil {
				t.Fatal(err)
			}
		}
		if views24h(t, missed) {
			t.Fatal("with only Mon 07:00 and Tue 09:00 passes, the 24h Check-in should be missed")
		}

		data := t.TempDir()
		res, err := runPass(t, data, []pass.Collector{fakeCollector(t, fixture)}, clock(mon7))
		if err != nil || res.Short || len(res.Record.Sources[0].Due) != 0 {
			t.Fatalf("Mon 07:00 full pass: %+v %v", res, err)
		}
		res, err = runPass(t, data, []pass.Collector{fakeCollector(t, fixture)}, clock(mon7.Add(2*time.Hour)))
		if err != nil || !res.Short || len(res.Paths) != 1 || len(res.Record.ShortPasses) != 1 {
			t.Fatalf("Mon 09:00 short pass: paths %v, record %+v, %v", res.Paths, res.Record, err)
		}
		if !views24h(t, data) {
			t.Fatal("the Mon 09:00 short pass did not read the 24h views")
		}
		res, err = runPass(t, data, []pass.Collector{fakeCollector(t, fixture)}, clock(mon7.Add(5*time.Hour)))
		if err != nil || !res.Short || len(res.Paths) != 0 {
			t.Fatalf("Mon 12:00 short pass with nothing to do wrote %v (%v)", res.Paths, err)
		}
	})

	t.Run("a short pass reads a 24h Check-in that became due after the full pass", func(t *testing.T) {
		fixture := t.TempDir()
		writeFixture(t, fixture, `{"posts":[{"platform":"youtube","id":"s2","url":"https://example.com/youtube/s2","published_at":"2026-01-11T10:00:00-08:00"}],
			"numbers":{"https://example.com/youtube/s2":{"views":510}},"account_totals":[]}`)
		mon9 := time.Date(2026, 1, 12, 9, 0, 0, 0, content.Pacific)
		tue1030 := time.Date(2026, 1, 13, 10, 30, 0, 0, content.Pacific)
		read24h := func(t *testing.T, data string) bool {
			t.Helper()
			set, err := loadSet(t, data)
			if err != nil {
				t.Fatal(err)
			}
			return len(pass.DueReads(set, content.Platforms, mon9.Add(3*time.Hour))) == 0
		}

		missed := t.TempDir()
		for _, at := range []time.Time{mon9, tue1030} {
			if _, err := runPass(t, missed, []pass.Collector{fakeCollector(t, fixture)}, clock(at)); err != nil {
				t.Fatal(err)
			}
		}
		if read24h(t, missed) {
			t.Fatal("with only Mon 09:00 and Tue 10:30 passes, the 24h Check-in should be missed")
		}

		data := t.TempDir()
		res, err := runPass(t, data, []pass.Collector{fakeCollector(t, fixture)}, clock(mon9))
		if err != nil || res.Short || len(res.Record.Sources[0].Due) != 0 {
			t.Fatalf("Mon 09:00 full pass, Post 23h old: %+v %v", res.Record, err)
		}
		res, err = runPass(t, data, []pass.Collector{fakeCollector(t, fixture)}, clock(mon9.Add(3*time.Hour)))
		if err != nil || !res.Short || len(res.Attempts) != 1 || res.Attempts[0].Pass != runs.LateReads || len(res.Attempts[0].Archived) != 1 {
			t.Fatalf("Mon 12:00 short pass: %+v %v", res.Attempts, err)
		}
		if !read24h(t, data) {
			t.Fatal("the Mon 12:00 short pass did not read the 24h views")
		}
	})

	t.Run("a short pass leaves a Check-in that can wait for tomorrow's full pass", func(t *testing.T) {
		post := `{"platform":"youtube","id":"w1","url":"https://example.com/youtube/w1","published_at":"2026-01-05T08:00:00-08:00"}`
		unread, readable := t.TempDir(), t.TempDir()
		writeFixture(t, unread, `{"posts":[`+post+`],"numbers":{},"account_totals":[]}`)
		writeFixture(t, readable, `{"posts":[`+post+`],"numbers":{"https://example.com/youtube/w1":{"views":2100}},"account_totals":[]}`)
		data := t.TempDir()
		mon9 := time.Date(2026, 1, 12, 9, 0, 0, 0, content.Pacific)
		res, err := runPass(t, data, []pass.Collector{fakeCollector(t, unread)}, clock(mon9))
		if err != nil || len(res.Record.Sources[0].Due) != 1 || len(res.Record.Sources[0].Archived) != 1 {
			t.Fatalf("Mon 09:00: 7d due but the source had no numbers yet: %+v %v", res.Record, err)
		}
		res, err = runPass(t, data, []pass.Collector{fakeCollector(t, readable)}, clock(mon9.Add(3*time.Hour)))
		if err != nil || !res.Short || len(res.Attempts) != 0 || len(res.Paths) != 0 {
			t.Fatalf("Mon 12:00 short pass read a 7d Check-in that was due at the full pass and is open until Wed: %+v (%v)", res.Attempts, err)
		}
		res, err = runPass(t, data, []pass.Collector{fakeCollector(t, readable)}, clock(mon9.Add(24*time.Hour)))
		if err != nil || res.Short || len(source(res.Record, "fake").Archived) != 2 {
			t.Fatalf("Tue 09:00 full pass should read it: %+v %v", res.Record, err)
		}
	})

	t.Run("a source that fails at 9:00 is read at 12:00, and every attempt is kept", func(t *testing.T) {
		data := sheetData(t)
		c := &flaky{Collector: fakeCollector(t, "../../testdata/pass/fake"), down: true}
		nine := time.Date(2026, 1, 13, 9, 0, 0, 0, content.Pacific)
		res, err := runPass(t, data, []pass.Collector{c}, clock(nine))
		if err != nil || source(res.Record, "fake").Status != runs.Skipped {
			t.Fatalf("9:00: %+v %v", res.Record, err)
		}
		res, err = runPass(t, data, []pass.Collector{c}, clock(nine.Add(90*time.Minute)))
		if err != nil || len(res.Attempts) != 1 || res.Attempts[0].Reason != "expired login" || len(res.Paths) != 0 || len(runRecord(t, data, nine).Attempts) != 2 {
			t.Fatalf("10:30, still down: attempts %+v, paths %v (%v)", res.Attempts, res.Paths, err)
		}
		c.down = false
		res, err = runPass(t, data, []pass.Collector{c}, clock(nine.Add(3*time.Hour)))
		if err != nil {
			t.Fatal(err)
		}
		s := source(res.Record, "fake")
		if !res.Short || s.Status != runs.Read || s.Reason != "" || s.LastReadOn != "2026-01-13" || len(s.Archived) != 2 || len(res.Record.Sources) != 1 {
			t.Fatalf("12:00: %+v", res.Record)
		}
		if len(res.Attempts) != 1 || res.Attempts[0].Status != runs.Read {
			t.Fatalf("12:00 attempts %+v", res.Attempts)
		}
		var got []string
		for _, a := range runRecord(t, data, nine).Attempts {
			got = append(got, fmt.Sprintf("%s %s %s %s %q", a.At.In(content.Pacific).Format("15:04"), a.Pass, a.Source.Source, a.Status, a.Reason))
		}
		want := `[09:00 full fake skipped "expired login" 10:30 retry fake skipped "expired login" 12:00 retry fake read ""]`
		if fmt.Sprint(got) != want {
			t.Fatalf("attempts %v\nwant %s", got, want)
		}
		if stored := runRecord(t, data, nine); fmt.Sprintf("%+v", stored.Sources) != fmt.Sprintf("%+v", res.Record.Sources) {
			t.Fatalf("the store folds the day differently:\n%+v\nvs the pass's\n%+v", stored.Sources, res.Record.Sources)
		}
	})

	t.Run("two collectors for one source are refused", func(t *testing.T) {
		data := sheetData(t)
		c := fakeCollector(t, "../../testdata/pass/fake")
		if _, err := runPass(t, data, []pass.Collector{c, c}, clock(passTime)); err == nil || !strings.Contains(err.Error(), `"fake"`) {
			t.Fatalf("want a duplicate source error, got %v", err)
		}
		if _, ok, err := store.RunRecord(withStore(t, data), passTime); ok || err != nil {
			t.Fatalf("a refused pass wrote a run record: %v", err)
		}
	})

	t.Run("a response that does not parse is not kept", func(t *testing.T) {
		data := sheetData(t)
		res, err := runPass(t, data, []pass.Collector{broken{}}, clock(passTime))
		if err != nil {
			t.Fatal(err)
		}
		if s := source(res.Record, "fake"); s.Status != runs.Skipped || !strings.HasPrefix(s.Reason, "failed: ") {
			t.Fatalf("fake %+v", s)
		}
		if _, err := os.Stat(filepath.Join(data, "raw", "fake")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("an unparsed response was kept: %v", err)
		}
	})
}

func writeFixture(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "platform.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

type flaky struct {
	pass.Collector
	down bool
}

func (f *flaky) List(now time.Time) (pass.Response, error) {
	if f.down {
		return pass.Response{}, pass.Skip("expired login")
	}
	return f.Collector.List(now)
}

type broken struct{}

func (broken) Source() string                { return fake.Source }
func (broken) Platforms() []content.Platform { return content.Platforms }
func (broken) List(time.Time) (pass.Response, error) {
	return pass.Response{Name: "list.json", Body: []byte(`{"at": "not a time"}`)}, nil
}
func (broken) Read(time.Time, []pass.Due) (pass.Response, error) { return pass.Response{}, nil }

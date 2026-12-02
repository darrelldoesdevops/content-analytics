package instagram_test

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
	"github.com/darrelldoesdevops/content-analytics/internal/fake/instagramapi"
	"github.com/darrelldoesdevops/content-analytics/internal/instagram"
	"github.com/darrelldoesdevops/content-analytics/internal/pass"
	"github.com/darrelldoesdevops/content-analytics/internal/runs"
	"github.com/darrelldoesdevops/content-analytics/internal/store"
	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

const (
	apiDir     = "../../testdata/instagram/api"
	expiredDir = "../../testdata/instagram/api-expired"
	firstToken = "made-up-ig-token-1"
	newToken   = "made-up-ig-token-2"
)

var passTime = time.Date(2026, 1, 13, 18, 0, 0, 0, content.Pacific)

func clock(t time.Time) func() time.Time { return func() time.Time { return t } }

type setup struct {
	repo, data, token string
	api               *instagramapi.Server
}

func newSetup(t *testing.T, fixtures, gitignore, tokenJSON string) setup {
	t.Helper()
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(k, "")
		if err := os.Unsetenv(k); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	repo := t.TempDir()
	if out, err := testexec.Command(t, "git", "-C", repo, "init", "--quiet").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	if err := os.WriteFile(filepath.Join(repo, ".gitignore"), []byte(gitignore), 0o644); err != nil {
		t.Fatal(err)
	}
	data := filepath.Join(repo, "data")
	if err := os.Mkdir(data, 0o755); err != nil {
		t.Fatal(err)
	}
	token, err := instagram.TokenPath(data)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(token, []byte(tokenJSON), 0o600); err != nil {
		t.Fatal(err)
	}
	api, err := instagramapi.Start(fixtures)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(api.Close)
	return setup{repo: repo, data: data, token: token, api: api}
}

func (s setup) collector() *instagram.Collector {
	return instagram.New(s.api.URL, s.token, s.api.Client())
}

func (s setup) run(t *testing.T, now time.Time) pass.Result {
	t.Helper()
	db, err := store.OpenRecord(s.data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	res, err := pass.Run(db, s.data, []pass.Collector{s.collector()}, clock(now))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func query(t *testing.T, data, q string) []string {
	t.Helper()
	db, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query(q)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	cols, _ := rows.Columns()
	var out []string
	for rows.Next() {
		vals := make([]sql.NullString, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		parts := make([]string, len(vals))
		for i, v := range vals {
			parts[i] = v.String
			if !v.Valid {
				parts[i] = "NULL"
			}
		}
		out = append(out, strings.Join(parts, "|"))
	}
	return out
}

const ignored = ".ig-token*.json\n/data/\n"

func TestPass(t *testing.T) {
	s := newSetup(t, apiDir, ignored, `{"access_token": "`+firstToken+`"}`)
	res := s.run(t, passTime)

	if len(res.Attempts) != 1 {
		t.Fatalf("attempts %+v", res.Attempts)
	}
	got := res.Attempts[0].Source
	if got.Status != runs.Read || got.Listed != 2 || got.Reads != 2 || len(got.Due) != 2 || len(got.Archived) != 2 {
		t.Fatalf("instagram attempt %+v", got)
	}

	t.Run("lists Reels only, with link and publish time, back to the 28-day limit", func(t *testing.T) {
		want := []string{
			"instagram17900000000000001-instagram|https://www.instagram.com/reel/MadeUpReelA/|2026-01-06T01:30:00Z",
			"instagram17900000000000003-instagram|https://www.instagram.com/reel/MadeUpReelC/|2026-01-12T22:10:00Z",
		}
		if got := query(t, s.data, `SELECT id, url, published_at FROM posts ORDER BY id`); strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("posts:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		for _, r := range s.api.Requests() {
			if strings.Contains(r, "after=page3") {
				t.Errorf("paged past media older than the limit: %s", r)
			}
		}
	})

	t.Run("reads due Reels into numbers with source api and the time read", func(t *testing.T) {
		rows := query(t, s.data, `SELECT metric, value FROM numbers WHERE post_id = 'instagram17900000000000001-instagram' ORDER BY metric`)
		want := []string{
			"accounts_reached|3900", "comments|18", "likes|210", "reposts|3", "saves|40", "shares|25", "views|5400",
		}
		if strings.Join(rows, "\n") != strings.Join(want, "\n") {
			t.Fatalf("numbers:\n%s\nwant:\n%s", strings.Join(rows, "\n"), strings.Join(want, "\n"))
		}
		how := query(t, s.data, `SELECT DISTINCT kind, source, read_at FROM numbers`)
		if len(how) != 1 || how[0] != "poll|api|"+passTime.UTC().Format(time.RFC3339) {
			t.Fatalf("numbers were read as %v", how)
		}
	})

	t.Run("a real 0 is stored as 0 and a missing value stays missing", func(t *testing.T) {
		got := query(t, s.data, `SELECT metric, value FROM numbers WHERE post_id = 'instagram17900000000000003-instagram' ORDER BY metric`)
		if strings.Join(got, ",") != "accounts_reached|700,comments|0,likes|40,views|900" {
			t.Fatalf("Reel C numbers %v", got)
		}
		obs := query(t, s.data, `SELECT check_in, metric, status, quote(value) FROM observations WHERE post_id = 'instagram17900000000000003-instagram' AND check_in IN ('24h', '7d') AND metric IN ('comments', 'reposts', 'saves', 'views') ORDER BY check_in, metric`)
		want := "24h|views|read|900,7d|comments|not_yet_read|NULL,7d|reposts|not_yet_read|NULL,7d|saves|not_yet_read|NULL,7d|views|not_yet_read|NULL"
		if strings.Join(obs, ",") != want {
			t.Fatalf("Reel C observations %v\nwant %s", obs, want)
		}
	})

	t.Run("watch time and skip rate stay in the archive only", func(t *testing.T) {
		if got := query(t, s.data, `SELECT count(*) FROM numbers WHERE metric LIKE '%watch_time%' OR metric LIKE '%skip%'`); got[0] != "0" {
			t.Fatalf("%s numbers for undocumented units", got[0])
		}
		b, err := os.ReadFile(filepath.Join(s.data, filepath.FromSlash(got.Archived[1])))
		if err != nil || !strings.Contains(string(b), "ig_reels_avg_watch_time") || !strings.Contains(string(b), "reels_skip_rate") {
			t.Fatalf("the archive lacks watch time or skip rate (%v)", err)
		}
	})

	t.Run("a rejected metric is dropped and retried, and the archive says why", func(t *testing.T) {
		var reelC []string
		for _, r := range s.api.Requests() {
			if strings.Contains(r, "/17900000000000003/insights?") {
				reelC = append(reelC, r)
			}
		}
		if len(reelC) != 2 || !strings.Contains(reelC[0], "reposts") || strings.Contains(reelC[1], "reposts") || !strings.Contains(reelC[1], "reels_skip_rate") {
			t.Fatalf("Reel C requests %v", reelC)
		}
		b, err := os.ReadFile(filepath.Join(s.data, filepath.FromSlash(got.Archived[1])))
		if err != nil {
			t.Fatal(err)
		}
		var a struct {
			Calls []struct {
				Rejected []string        `json:"rejected"`
				Status   int             `json:"status"`
				Body     json.RawMessage `json:"body"`
			} `json:"calls"`
		}
		if err := json.Unmarshal(b, &a); err != nil {
			t.Fatal(err)
		}
		found := false
		for _, c := range a.Calls {
			if strings.Join(c.Rejected, ",") == "reposts" && c.Status == 400 && strings.Contains(string(c.Body), "does not support the reposts metric") {
				found = true
			}
		}
		if !found {
			t.Fatalf("no archived call records reposts as rejected with its reason:\n%s", b)
		}
	})

	t.Run("reads yesterday's account totals, re-reads the day 48 hours settled, and keeps the follow_type breakdown as returned", func(t *testing.T) {
		want := []string{
			"accounts_reached|1000|2026-01-10", "interactions|95|2026-01-10", "views|1500|2026-01-10",
			"accounts_reached|1200|2026-01-12", "follows_and_unfollows_follower|12|2026-01-12", "follows_and_unfollows_non_follower|3|2026-01-12", "interactions|140|2026-01-12", "views|1800|2026-01-12",
		}
		got := query(t, s.data, `SELECT metric, value, from_day FROM account_totals WHERE platform = 'instagram' AND from_day = through_day AND source = 'api' ORDER BY from_day, metric`)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("account totals:\n%s", strings.Join(got, "\n"))
		}
	})

	t.Run("never requests a deprecated metric", func(t *testing.T) {
		for _, r := range s.api.Requests() {
			for _, m := range instagram.Deprecated {
				if strings.Contains(r, m) {
					t.Errorf("request %s names %s", r, m)
				}
			}
		}
	})

	t.Run("no token in any Raw read, the store's dump or the run record", func(t *testing.T) {
		if _, err := store.WriteDump(mustOpen(t, s.data), s.data, false); err != nil {
			t.Fatal(err)
		}
		seen := 0
		err := filepath.WalkDir(s.data, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			seen++
			if strings.Contains(string(b), "made-up-ig-token") {
				t.Errorf("%s holds a token", path)
			}
			return nil
		})
		if err != nil || seen < 4 {
			t.Fatalf("walked %d files (%v)", seen, err)
		}
		b, err := os.ReadFile(filepath.Join(s.data, filepath.FromSlash(got.Archived[0])))
		if err != nil || !strings.Contains(string(b), "access_token=REDACTED") {
			t.Fatalf("the archived media page does not show the paging link's token redacted (%v)", err)
		}
		rec, _ := json.Marshal(res)
		if strings.Contains(string(rec), "made-up-ig-token") {
			t.Fatal("the pass result holds a token")
		}
	})

	t.Run("the archive rebuilds into the same numbers", func(t *testing.T) {
		before := query(t, s.data, `SELECT post_id, metric, value, source, read_at FROM numbers ORDER BY 1, 2`)
		copyDir := t.TempDir()
		if err := os.CopyFS(filepath.Join(copyDir, "raw"), os.DirFS(filepath.Join(s.data, "raw"))); err != nil {
			t.Fatal(err)
		}
		if _, err := store.Rebuild(copyDir); err != nil {
			t.Fatal(err)
		}
		after := query(t, copyDir, `SELECT post_id, metric, value, source, read_at FROM numbers ORDER BY 1, 2`)
		if strings.Join(before, "\n") != strings.Join(after, "\n") {
			t.Fatalf("rebuilt numbers differ:\n%s\nwant:\n%s", strings.Join(after, "\n"), strings.Join(before, "\n"))
		}
	})
}

func mustOpen(t *testing.T, data string) *sql.DB {
	t.Helper()
	db, err := store.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func TestLoginAgain(t *testing.T) {
	t.Run("a token Instagram refuses skips Instagram with log in again in the run record", func(t *testing.T) {
		s := newSetup(t, expiredDir, ignored, `{"access_token": "`+firstToken+`"}`)
		res := s.run(t, passTime)
		got := res.Attempts[0].Source
		if got.Status != runs.Skipped || !strings.HasPrefix(got.Reason, instagram.LoginAgain) || strings.Contains(got.Reason, firstToken) {
			t.Fatalf("attempt %+v", got)
		}
		rows := query(t, s.data, `SELECT status, reason FROM run_records WHERE source = 'instagram'`)
		if len(rows) != 1 || !strings.HasPrefix(rows[0], "skipped|"+instagram.LoginAgain) {
			t.Fatalf("run_records %v", rows)
		}
	})

	t.Run("a token past its expiry skips without calling Instagram", func(t *testing.T) {
		s := newSetup(t, apiDir, ignored, `{"access_token": "`+firstToken+`", "expires_at": "2026-01-10T00:00:00Z"}`)
		res := s.run(t, passTime)
		got := res.Attempts[0].Source
		if got.Status != runs.Skipped || !strings.Contains(got.Reason, instagram.LoginAgain+": the token in") || !strings.Contains(got.Reason, "expired on 2026-01-10") {
			t.Fatalf("attempt %+v", got)
		}
		if r := s.api.Requests(); len(r) != 0 {
			t.Fatalf("called Instagram with an expired token: %v", r)
		}
	})

	t.Run("a token file git does not ignore is never read", func(t *testing.T) {
		s := newSetup(t, apiDir, "/data/\n", `{"access_token": "`+firstToken+`"}`)
		res := s.run(t, passTime)
		got := res.Attempts[0].Source
		if got.Status != runs.Skipped || !strings.Contains(got.Reason, "not ignored by git") || len(s.api.Requests()) != 0 {
			t.Fatalf("attempt %+v, requests %v", got, s.api.Requests())
		}
	})
}

func fixtureCopy(t *testing.T, replace map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(apiDir)); err != nil {
		t.Fatal(err)
	}
	for name, body := range replace {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestAPIErrors(t *testing.T) {
	t.Run("a Reel whose insights Instagram rejects as invalid is left unread and the rest are read", func(t *testing.T) {
		dir := fixtureCopy(t, map[string]string{"insights-17900000000000003.json": `{"error": {"message": "(#100) Invalid parameter", "type": "OAuthException", "code": 100}}`})
		s := newSetup(t, dir, ignored, `{"access_token": "`+firstToken+`"}`)
		got := s.run(t, passTime).Attempts[0].Source
		if got.Status != runs.Read || got.Reads != 1 {
			t.Fatalf("attempt %+v", got)
		}
	})

	for _, tc := range []struct {
		code   int
		reason string
	}{
		{4, "Instagram rate limit; the next slot retries: " + reelC + ": (#4) made-up message"},
		{613, "Instagram rate limit; the next slot retries: " + reelC + ": (#613) made-up message"},
		{10, "check the app's permissions: " + reelC + ": (#10) made-up message"},
		{230, "check the app's permissions: " + reelC + ": (#230) made-up message"},
		{102, instagram.LoginAgain + ": Instagram ended the session: " + reelC + ": (#102) made-up message"},
		{1, "failed: instagram: " + reelC + ": 400 (#1) made-up message"},
	} {
		t.Run(fmt.Sprintf("error %d skips Instagram saying %q, with no token", tc.code, tc.reason), func(t *testing.T) {
			dir := fixtureCopy(t, map[string]string{"insights-17900000000000003.json": fmt.Sprintf(`{"error": {"message": "(#%d) made-up message", "type": "OAuthException", "code": %d}}`, tc.code, tc.code)})
			s := newSetup(t, dir, ignored, `{"access_token": "`+firstToken+`"}`)
			got := s.run(t, passTime).Attempts[0].Source
			if got.Status != runs.Skipped || got.Reason != tc.reason || strings.Contains(got.Reason, "made-up-ig-token") {
				t.Fatalf("attempt %+v", got)
			}
		})
	}
}

const reelC = "GET /v27.0/17900000000000003/insights?metric=views,reach,likes,comments,shares,saved,ig_reels_avg_watch_time,ig_reels_video_view_total_time,reels_skip_rate"

func TestSkipNamesTheCall(t *testing.T) {
	dir := fixtureCopy(t, map[string]string{"accounts.json": `{"error": {"message": "(#10) Application does not have permission for this action", "type": "OAuthException", "code": 10}}`})
	s := newSetup(t, dir, ignored, `{"access_token": "`+firstToken+`"}`)
	got := s.run(t, passTime).Attempts[0].Source
	want := "check the app's permissions: GET /v27.0/me/assigned_instagram_accounts?fields=id,username: (#10) Application does not have permission for this action"
	if got.Status != runs.Skipped || got.Reason != want {
		t.Fatalf("reason %q\nwant %q", got.Reason, want)
	}
	rows := query(t, s.data, `SELECT reason FROM run_records WHERE source = 'instagram'`)
	if len(rows) != 1 || rows[0] != want {
		t.Fatalf("run_records %v", rows)
	}
}

func TestReelsWithoutProductType(t *testing.T) {
	dir := fixtureCopy(t, map[string]string{"rejected.json": `{"media": {"media_product_type": "(#100) Tried accessing nonexisting field (media_product_type)"}}`})
	s := newSetup(t, dir, ignored, `{"access_token": "`+firstToken+`"}`)
	got := s.run(t, passTime).Attempts[0].Source
	if got.Status != runs.Read || got.Listed != 2 || got.Reads != 2 {
		t.Fatalf("attempt %+v", got)
	}
	posts := query(t, s.data, `SELECT id FROM posts ORDER BY id`)
	if strings.Join(posts, ",") != "instagram17900000000000001-instagram,instagram17900000000000003-instagram" {
		t.Fatalf("posts %v", posts)
	}
}

func TestReadWithoutList(t *testing.T) {
	s := newSetup(t, apiDir, ignored, `{"access_token": "`+firstToken+`"}`)
	due := []pass.Due{{Post: content.Post{Platform: content.Instagram, URL: "https://instagram.com/reel/MadeUpReelA"}, CheckIn: content.CheckIns[1]}}
	resp, err := s.collector().Read(passTime, due)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Name != "read.json" || !strings.Contains(string(resp.Body), "/17900000000000001/insights?") {
		t.Fatalf("a short pass's Read without List gave %s:\n%s", resp.Name, resp.Body)
	}
}

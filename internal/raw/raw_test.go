package raw

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

const sheetPath = "../../testdata/t01-sheet.csv"

var now = time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)

func readSheet(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(sheetPath)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func findRead(t *testing.T, reads []Read, post content.PostID, readAt string) Read {
	t.Helper()
	want, err := time.Parse(time.RFC3339, readAt)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range reads {
		if r.Post == post && r.ReadAt.Equal(want) {
			return r
		}
	}
	t.Fatalf("no read of %s at %s", post, readAt)
	return Read{}
}

func entry(views float64, readAt time.Time) Entry {
	var nums content.Numbers
	nums.Set("views", views)
	return Entry{Piece: "t01-A1", Platform: content.TikTok, ReadAt: readAt, Source: content.Manual, Numbers: nums}
}

func TestParseSheet(t *testing.T) {
	t.Run("makes one post per piece per platform", func(t *testing.T) {
		set, err := ParseSheet(readSheet(t), "t01", "raw/sheet/2026-01-04/t01.csv")
		if err != nil {
			t.Fatal(err)
		}
		set.Posts = mergePosts(set.Posts, set.Reads)
		if len(set.Posts) != 6 {
			t.Fatalf("got %d posts, want 2 pieces x 3 platforms", len(set.Posts))
		}
		p := set.Posts[0]
		if p.ID != "t01-A1-instagram" || p.Piece != "t01-A1" || p.Batch != "t01" || p.PieceName != "A1" || p.URL != "" {
			t.Fatalf("first post %+v", p)
		}
		if len(set.Reads) != 4 {
			t.Fatalf("got %d reads, want the 4 rows that hold numbers", len(set.Reads))
		}
	})

	t.Run("keeps blank cells missing and zeros as zero", func(t *testing.T) {
		set, err := ParseSheet(readSheet(t), "t01", "raw/sheet/2026-01-04/t01.csv")
		if err != nil {
			t.Fatal(err)
		}
		day7 := findRead(t, set.Reads, "t01-A1-tiktok", "2026-01-12T17:30:00-08:00")
		if v, ok := day7.Numbers.Get("follows_attributed"); !ok || v != 0 {
			t.Fatalf("follows_attributed typed as 0 must be a read 0, got %v %v", v, ok)
		}
		if v, ok := day7.Numbers.Get("views"); !ok || v != 9000 {
			t.Fatalf("views \"9,000\" = %v %v", v, ok)
		}
		if v, _ := day7.Numbers.Get("completion_percent"); v != 18.2 {
			t.Fatalf("completion \"18.2%%\" = %v", v)
		}
		day1 := findRead(t, set.Reads, "t01-A1-tiktok", "2026-01-06T17:10:00-08:00")
		if _, ok := day1.Numbers.Get("follows_attributed"); ok {
			t.Fatal("a blank follows_attributed cell came back as a number")
		}
		if day1.Source != content.Manual || day1.Kind != content.Poll || !day1.AsOf.Equal(day1.ReadAt) {
			t.Fatalf("sheet read %+v, want a manual poll as of its read time", day1)
		}
	})

	t.Run("refuses numbers without a read time", func(t *testing.T) {
		b := strings.Replace(string(readSheet(t)), "2026-01-06T17:10:00-08:00,24.2,1500", ",24.2,1500", 1)
		_, err := ParseSheet([]byte(b), "t01", "x.csv")
		if err == nil || !strings.Contains(err.Error(), "no observed_at") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("refuses a column it does not know", func(t *testing.T) {
		b := strings.Replace(string(readSheet(t)), "engaged_views", "mystery_views", 1)
		if _, err := ParseSheet([]byte(b), "t01", "x.csv"); err == nil {
			t.Fatal("an unknown column would be silently dropped")
		}
	})
}

func TestParseNumber(t *testing.T) {
	for _, c := range []struct {
		name string
		in   string
		want float64
		ok   bool
		err  bool
	}{
		{"empty", "", 0, false, false},
		{"blank", "  ", 0, false, false},
		{"zero", "0", 0, true, false},
		{"thousands separator", "1,234", 1234, true, false},
		{"percent", "12.5%", 12.5, true, false},
		{"not a number", "n/a", 0, false, true},
		{"negative", "-3", 0, false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			v, ok, err := ParseNumber(c.in)
			if v != c.want || ok != c.ok || (err != nil) != c.err {
				t.Errorf("ParseNumber(%q) = %v, %v, %v", c.in, v, ok, err)
			}
		})
	}
}

func TestImportSheet(t *testing.T) {
	t.Run("copies bytes once and loads", func(t *testing.T) {
		data := t.TempDir()
		rel, copied, err := ImportSheet(data, sheetPath, "t01", now)
		if err != nil || !copied || rel != "raw/sheet/2026-01-20/t01-090000.csv" {
			t.Fatalf("first import: %q %v %v", rel, copied, err)
		}
		got, _ := os.ReadFile(filepath.Join(data, rel))
		if string(got) != string(readSheet(t)) {
			t.Fatal("the Raw read is not a byte-for-byte copy")
		}
		again, copied, err := ImportSheet(data, sheetPath, "t01", now.Add(48*time.Hour))
		if err != nil || copied || again != rel {
			t.Fatalf("second import: %q %v %v, want the existing copy", again, copied, err)
		}
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(set.Posts) != 6 || len(set.Reads) != 4 {
			t.Fatalf("loaded %d posts and %d reads", len(set.Posts), len(set.Reads))
		}
	})

	t.Run("an edited sheet the same day keeps both copies", func(t *testing.T) {
		data := t.TempDir()
		first, _, err := ImportSheet(data, sheetPath, "t01", now)
		if err != nil {
			t.Fatal(err)
		}
		edited := filepath.Join(t.TempDir(), "sheet.csv")
		b := strings.ReplaceAll(string(readSheet(t)), "https://example.com/tiktok/a1", "https://example.com/tiktok/a1-new")
		if err := os.WriteFile(edited, []byte(b), 0o644); err != nil {
			t.Fatal(err)
		}
		second, copied, err := ImportSheet(data, edited, "t01", now.Add(time.Hour))
		if err != nil || !copied || second == first {
			t.Fatalf("second import %q %v %v", second, copied, err)
		}
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range set.Posts {
			if p.ID == "t01-A1-tiktok" && p.URL != "https://example.com/tiktok/a1-new" {
				t.Fatalf("the later import did not win: %s", p.URL)
			}
		}
	})
}

func TestWriteManual(t *testing.T) {
	t.Run("round trips", func(t *testing.T) {
		data := t.TempDir()
		var nums content.Numbers
		nums.Set("views", 321)
		nums.Set("shares", 0)
		readAt := time.Date(2026, 1, 7, 17, 5, 0, 0, content.Pacific)
		pub := time.Date(2026, 1, 6, 17, 4, 0, 0, content.Pacific)
		e := Entry{Piece: "t01-A2", Platform: content.TikTok, ReadAt: readAt, Source: content.Manual, PublishedAt: &pub, Numbers: nums}
		rel, err := WriteManual(data, e, now)
		if err != nil {
			t.Fatal(err)
		}
		if rel != "raw/manual/2026-01-07/20260120T170000.000Z-t01-A2-tiktok.json" {
			t.Fatalf("path %s", rel)
		}
		b, _ := os.ReadFile(filepath.Join(data, rel))
		r, err := ParseManual(b, rel)
		if err != nil {
			t.Fatal(err)
		}
		if r.Post != "t01-A2-tiktok" || !r.ReadAt.Equal(readAt) || !r.PublishedAt.Equal(pub) || r.Kind != content.Poll {
			t.Fatalf("read back %+v", r)
		}
		if v, ok := r.Numbers.Get("shares"); !ok || v != 0 {
			t.Fatalf("shares %v %v", v, ok)
		}
		if _, ok := r.Numbers.Get("likes"); ok {
			t.Fatal("likes was not entered")
		}
		if _, err := WriteManual(data, e, now); err == nil {
			t.Fatal("a second write to the same file must fail; Raw reads are never edited")
		}
	})

	t.Run("files a daily bucket under its read date", func(t *testing.T) {
		var nums content.Numbers
		nums.Set("shares", 4)
		through := time.Date(2026, 1, 12, 0, 0, 0, 0, content.Pacific)
		e := Entry{Piece: "t01-A1", Platform: content.YouTube, ReadAt: now, DailyThrough: &through, Source: content.StudioExport, Numbers: nums}
		rel, err := WriteManual(t.TempDir(), e, now)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(rel, "raw/manual/2026-01-20/") {
			t.Fatalf("filed under %s, want the read date", rel)
		}
	})

	t.Run("entries in the same second do not collide", func(t *testing.T) {
		data := t.TempDir()
		if _, err := WriteManual(data, entry(1, now), now); err != nil {
			t.Fatal(err)
		}
		if _, err := WriteManual(data, entry(2, now), now.Add(3*time.Millisecond)); err != nil {
			t.Fatal(err)
		}
	})
}

func TestParseManual(t *testing.T) {
	t.Run("a daily bucket stands at the end of its day", func(t *testing.T) {
		b := []byte(`{"piece":"t01-A1","platform":"youtube","read_at":"2026-01-20T09:00:00-08:00","kind":"daily","through":"2026-01-12","source":"studio_export","entered_at":"2026-01-20T09:00:00.000-08:00","numbers":{"shares":4}}`)
		r, err := ParseManual(b, "x.json")
		if err != nil {
			t.Fatal(err)
		}
		if want := time.Date(2026, 1, 13, 0, 0, 0, 0, content.Pacific); r.Kind != content.Daily || !r.AsOf.Equal(want) {
			t.Fatalf("as of %v kind %s", r.AsOf, r.Kind)
		}
	})

	t.Run("refuses null and unknown metrics", func(t *testing.T) {
		base := `{"piece":"t01-A1","platform":"tiktok","read_at":"2026-01-07T17:00:00-08:00","kind":"poll","source":"manual","entered_at":"2026-01-07T17:00:00-08:00","numbers":%s}`
		for _, c := range []struct{ name, nums string }{
			{"null", `{"views":null}`},
			{"unknown metric", `{"viewz":3}`},
			{"no numbers", `{}`},
			{"negative", `{"views":-1}`},
		} {
			t.Run(c.name, func(t *testing.T) {
				if _, err := ParseManual([]byte(strings.Replace(base, "%s", c.nums, 1)), "x.json"); err == nil {
					t.Errorf("numbers %s parsed", c.nums)
				}
			})
		}
	})
}

func TestLoad(t *testing.T) {
	t.Run("refuses a file it cannot read", func(t *testing.T) {
		data := t.TempDir()
		path := filepath.Join(data, "raw", "youtube", "2026-01-07", "report.csv")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(data); err == nil || !strings.Contains(err.Error(), "no reader") {
			t.Fatalf("got %v", err)
		}
	})

	t.Run("skips finder files", func(t *testing.T) {
		data := t.TempDir()
		if _, _, err := ImportSheet(data, sheetPath, "t01", now); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(data, "raw", "sheet", ".DS_Store"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(data); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a replacing read drops the one it names", func(t *testing.T) {
		data := t.TempDir()
		if _, _, err := ImportSheet(data, sheetPath, "t01", now); err != nil {
			t.Fatal(err)
		}
		typo, err := WriteManual(data, entry(12340, now.Add(-10*time.Minute)), now.Add(-10*time.Minute))
		if err != nil {
			t.Fatal(err)
		}
		fix := entry(1234, now.Add(-10*time.Minute))
		fix.Replaces = typo
		if _, err := WriteManual(data, fix, now); err != nil {
			t.Fatal(err)
		}
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range set.Reads {
			if r.Path == typo {
				t.Fatal("the replaced Raw read is still loaded")
			}
		}
		if _, err := os.Stat(filepath.Join(data, typo)); err != nil {
			t.Fatal("the replaced Raw read must stay on disk, unedited")
		}
		dangling := entry(5, now)
		dangling.Replaces = "raw/manual/2026-01-20/nothing.json"
		if _, err := WriteManual(data, dangling, now.Add(time.Second)); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(data); err == nil {
			t.Fatal("a replaces field naming no Raw read was accepted")
		}
	})

	t.Run("the most recently entered publish time wins", func(t *testing.T) {
		data := t.TempDir()
		if _, _, err := ImportSheet(data, sheetPath, "t01", now); err != nil {
			t.Fatal(err)
		}
		early := time.Date(2026, 1, 5, 17, 2, 0, 0, content.Pacific)
		late := time.Date(2026, 1, 5, 17, 9, 0, 0, content.Pacific)
		a := entry(10, time.Date(2026, 1, 9, 17, 0, 0, 0, content.Pacific))
		a.PublishedAt = &early
		b := entry(20, time.Date(2026, 1, 7, 17, 0, 0, 0, content.Pacific))
		b.PublishedAt = &late
		if _, err := WriteManual(data, a, now); err != nil {
			t.Fatal(err)
		}
		if _, err := WriteManual(data, b, now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range set.Posts {
			if p.ID == "t01-A1-tiktok" && !p.Published.Equal(late) {
				t.Fatalf("published %v, want the later entry's %v even though its read is older", p.Published, late)
			}
		}
	})
}

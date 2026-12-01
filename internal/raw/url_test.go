package raw

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestURL(t *testing.T) {
	t.Run("round trips", func(t *testing.T) {
		data := t.TempDir()
		e := entry(10, time.Date(2026, 1, 9, 17, 0, 0, 0, content.Pacific))
		e.URL = "https://example.com/tiktok/a1-reup"
		rel, err := WriteManual(data, e, now)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := os.ReadFile(filepath.Join(data, rel))
		if !strings.Contains(string(b), `"url": "https://example.com/tiktok/a1-reup"`) {
			t.Fatalf("no url in the Raw read:\n%s", b)
		}
		r, err := ParseManual(b, rel)
		if err != nil {
			t.Fatal(err)
		}
		if r.URL != e.URL {
			t.Fatalf("url %q", r.URL)
		}
	})

	t.Run("the last entered link wins", func(t *testing.T) {
		data := t.TempDir()
		if _, _, err := ImportSheet(data, sheetPath, "t01", now); err != nil {
			t.Fatal(err)
		}
		first := entry(10, time.Date(2026, 1, 9, 17, 0, 0, 0, content.Pacific))
		first.URL = "https://example.com/tiktok/a1-first"
		second := entry(20, time.Date(2026, 1, 7, 17, 0, 0, 0, content.Pacific))
		second.URL = "https://example.com/tiktok/a1-second"
		none := entry(30, time.Date(2026, 1, 8, 17, 0, 0, 0, content.Pacific))
		for i, e := range []Entry{first, second, none} {
			if _, err := WriteManual(data, e, now.Add(time.Duration(i)*time.Minute)); err != nil {
				t.Fatal(err)
			}
		}
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range set.Posts {
			if p.ID == "t01-A1-tiktok" && p.URL != second.URL {
				t.Fatalf("url %q, want the later entry's %q even though its read is older", p.URL, second.URL)
			}
		}
	})

	t.Run("refuses a bad link", func(t *testing.T) {
		base := `{"piece":"t01-A1","platform":"tiktok","read_at":"2026-01-07T17:00:00-08:00","kind":"poll","source":"manual","entered_at":"2026-01-07T17:00:00-08:00","url":%q,"numbers":{"views":3}}`
		for _, u := range []string{"example.com/a1", "ftp://example.com/a1", "https://", "https://exa mple.com/a1"} {
			t.Run(u, func(t *testing.T) {
				b := []byte(strings.Replace(base, "%q", `"`+u+`"`, 1))
				if _, err := ParseManual(b, "x.json"); err == nil {
					t.Errorf("url %q parsed", u)
				}
			})
		}
	})
}

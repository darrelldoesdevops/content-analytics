package raw

import (
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestPostType(t *testing.T) {
	published := time.Date(2026, 1, 5, 17, 0, 0, 0, content.Pacific)
	listed := func(url string, typ content.PostType) Listed {
		return Listed{Platform: content.YouTube, Key: "Vid00000001", URL: url, PublishedAt: &published, Type: typ, Path: "raw/youtube/2026-01-13/090000-list.json"}
	}

	t.Run("a listed Post keeps the latest type its Platform gave", func(t *testing.T) {
		set, err := Assemble(Parts{Listed: []Listed{
			listed("https://www.youtube.com/watch?v=Vid00000001", ""),
			listed("https://www.youtube.com/watch?v=Vid00000001", content.Short),
			listed("https://www.youtube.com/watch?v=Vid00000001", ""),
		}})
		if err != nil {
			t.Fatal(err)
		}
		if len(set.Posts) != 1 || set.Posts[0].Type != content.Short {
			t.Fatalf("posts %+v, want one short", set.Posts)
		}
	})

	t.Run("a Post with no type from its Platform has none", func(t *testing.T) {
		set, err := Assemble(Parts{Listed: []Listed{listed("https://www.youtube.com/watch?v=Vid00000001", "")}})
		if err != nil {
			t.Fatal(err)
		}
		if set.Posts[0].Type != "" {
			t.Fatalf("type %q, want none", set.Posts[0].Type)
		}
	})

	t.Run("every link to one YouTube video is one Post", func(t *testing.T) {
		want := LinkKey("https://www.youtube.com/watch?v=Vid00000001")
		for _, link := range []string{
			"https://youtube.com/shorts/Vid00000001",
			"https://www.youtube.com/shorts/Vid00000001?feature=share",
			"https://youtu.be/Vid00000001",
			"https://m.youtube.com/watch?v=Vid00000001&t=3",
			"https://www.youtube.com/live/Vid00000001",
		} {
			if got := LinkKey(link); got != want {
				t.Errorf("LinkKey(%s) = %q, want %q", link, got, want)
			}
		}
		if LinkKey("https://www.youtube.com/shorts/Vid00000002") == want {
			t.Error("two videos share a link key")
		}
		if LinkKey("https://example.com/shorts/b1") == LinkKey("https://example.com/youtube/b1") {
			t.Error("a link outside YouTube changed its key")
		}
	})
}

package raw

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

const (
	labelsPath = "../../testdata/labels.yaml"
	piecesPath = "../../testdata/t01/pieces.json"
)

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func vocabulary(t *testing.T) Vocabulary {
	t.Helper()
	v, err := ParseVocabulary(readFile(t, labelsPath), labelsPath)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func pieceByName(t *testing.T, pieces []PieceLabels, name string) PieceLabels {
	t.Helper()
	for _, p := range pieces {
		if p.Name == name {
			return p
		}
	}
	t.Fatalf("no Piece %s in %+v", name, pieces)
	return PieceLabels{}
}

func writeTemp(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestParseVocabulary(t *testing.T) {
	t.Run("has every value and alias", func(t *testing.T) {
		v := vocabulary(t)
		for _, c := range []struct {
			dim       content.Dimension
			in, value string
		}{
			{content.Job, "growth", "growth"},
			{content.Topic, "Help desk to DevOps", "help-desk-to-devops"},
			{content.Topic, "interviews", "interviews"},
			{content.Format, "a_vs_b_comparison", "this-vs-that"},
			{content.Format, "personal_learning_epiphany", "what-i-got-wrong"},
			{content.Format, "ranking_rating_tier_list", "rapid-fire-list"},
			{content.Format, "case_study", "story-from-the-job"},
			{content.Format, "breakdown_explainer", "explain-one-example"},
			{content.Look, "carousel_slideshow", "list-video-carousel"},
			{content.Look, "screen", "screen"},
			{content.Opening, "as-is", "as-is"},
			{content.CallToAction, "objection-handling", "objection-handling"},
		} {
			got, err := v.Value(c.dim, c.in)
			if err != nil || got != c.value {
				t.Errorf("%s %q = %q %v, want %q", c.dim, c.in, got, err, c.value)
			}
		}
		if _, err := v.Value(content.Format, "listicles"); err == nil {
			t.Error("an unknown format was accepted")
		}
	})

	t.Run("refuses a broken list", func(t *testing.T) {
		full := string(readFile(t, labelsPath))
		for _, c := range []struct{ name, yaml string }{
			{"unknown dimension", full + "mood:\n  calm: []\n"},
			{"missing dimension", strings.Replace(full, "opening:\n  as-is: []\n  question: []\n  teaser: []\n", "", 1)},
			{"alias of two values", strings.Replace(full, "screen: []", "screen: [talking_head]", 1)},
			{"alias that is another value", strings.Replace(full, "screen: []", "screen: [whiteboard]", 1)},
			{"empty dimension", strings.Replace(full, "opening:\n  as-is: []\n  question: []\n  teaser: []\n", "opening: {}\n", 1)},
			{"not yaml", "job: [\n"},
		} {
			t.Run(c.name, func(t *testing.T) {
				if _, err := ParseVocabulary([]byte(c.yaml), "labels.yaml"); err == nil {
					t.Error("accepted")
				}
			})
		}
	})
}

func TestParsePieces(t *testing.T) {
	registered := time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)

	t.Run("stores an alias as its value and a missing Label as nothing", func(t *testing.T) {
		batch, pieces, err := ParsePieces(readFile(t, piecesPath), vocabulary(t), "pieces.json", registered)
		if err != nil {
			t.Fatal(err)
		}
		if batch != "t01" || len(pieces) != 3 {
			t.Fatalf("batch %q with %d pieces", batch, len(pieces))
		}
		a1 := pieceByName(t, pieces, "A1")
		if a1.Piece != "t01-A1" || a1.Labels[content.Format] != "this-vs-that" || a1.Labels[content.Look] != "talking-head" {
			t.Errorf("A1 %+v", a1)
		}
		if a1.Links[content.TikTok] != "https://example.com/tiktok/a1-pieces" || !a1.RegisteredAt.Equal(registered) {
			t.Errorf("A1 links %v at %v", a1.Links, a1.RegisteredAt)
		}
		if a2 := pieceByName(t, pieces, "A2"); a2.Labels[content.Topic] != "help-desk-to-devops" {
			t.Errorf("A2 topic %q", a2.Labels[content.Topic])
		}
		a3 := pieceByName(t, pieces, "A3")
		for _, d := range []content.Dimension{content.Topic, content.Format, content.Look, content.Opening} {
			if v, ok := a3.Labels[d]; ok {
				t.Errorf("A3 %s = %q, want missing", d, v)
			}
		}
		if a3.Tactic != "" || a3.Labels[content.Job] != "sales" {
			t.Errorf("A3 %+v", a3)
		}
	})

	t.Run("an unknown value names the Piece, dimension and value", func(t *testing.T) {
		b := strings.Replace(string(readFile(t, piecesPath)), `"teaser"`, `"cold-open"`, 1)
		_, _, err := ParsePieces([]byte(b), vocabulary(t), "pieces.json", registered)
		if err == nil {
			t.Fatal("an unknown opening was accepted")
		}
		for _, want := range []string{"A2", "opening", `"cold-open"`} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%q does not name %s", err, want)
			}
		}
	})

	t.Run("refuses mistakes", func(t *testing.T) {
		full := string(readFile(t, piecesPath))
		for _, c := range []struct{ name, json string }{
			{"unknown field", strings.Replace(full, `"tactic": "Draw`, `"tactik": "Draw`, 1)},
			{"same Piece twice", strings.Replace(full, `"name": "A3"`, `"name": "A1"`, 1)},
			{"bad Piece name", strings.Replace(full, `"name": "A3"`, `"name": "A-3"`, 1)},
			{"no Piece name", strings.Replace(full, `"name": "A3",`, ``, 1)},
			{"bad batch", strings.Replace(full, `"batch": "t01"`, `"batch": "t 01"`, 1)},
			{"unknown platform", strings.Replace(full, `"youtube": "https`, `"myspace": "https`, 1)},
			{"bad link", strings.Replace(full, `https://example.com/youtube/a3`, `example.com/youtube/a3`, 1)},
			{"no pieces", `{"batch": "t01", "pieces": []}`},
		} {
			t.Run(c.name, func(t *testing.T) {
				if _, _, err := ParsePieces([]byte(c.json), vocabulary(t), "pieces.json", registered); err == nil {
					t.Error("accepted")
				}
			})
		}
	})
}

func TestRegister(t *testing.T) {
	t.Run("copies both files once", func(t *testing.T) {
		data := t.TempDir()
		r, err := Register(data, piecesPath, labelsPath, now)
		if err != nil {
			t.Fatal(err)
		}
		if !r.Copied || r.Batch != "t01" || r.Pieces != 3 ||
			r.PiecesPath != "raw/labels/2026-01-20/t01-20260120T170000Z-pieces.json" || r.LabelsPath != "raw/labels/2026-01-20/t01-20260120T170000Z-labels.yaml" {
			t.Fatalf("first register %+v", r)
		}
		if string(readFile(t, filepath.Join(data, r.PiecesPath))) != string(readFile(t, piecesPath)) ||
			string(readFile(t, filepath.Join(data, r.LabelsPath))) != string(readFile(t, labelsPath)) {
			t.Fatal("the Raw reads are not byte-for-byte copies")
		}
		again, err := Register(data, piecesPath, labelsPath, now.Add(time.Hour))
		if err != nil || again.Copied || again.PiecesPath != r.PiecesPath {
			t.Fatalf("second register %+v %v, want the existing copies", again, err)
		}
	})

	t.Run("a changed pieces.json keeps both and the latest wins", func(t *testing.T) {
		data := t.TempDir()
		first, err := Register(data, piecesPath, labelsPath, now)
		if err != nil {
			t.Fatal(err)
		}
		edited := writeTemp(t, "pieces.json", strings.Replace(string(readFile(t, piecesPath)), `"opening": "question"`, `"opening": "teaser"`, 1))
		second, err := Register(data, edited, labelsPath, now.Add(time.Hour))
		if err != nil || !second.Copied {
			t.Fatalf("second register %+v %v", second, err)
		}
		for _, rel := range []string{first.PiecesPath, first.LabelsPath, second.PiecesPath, second.LabelsPath} {
			if _, err := os.Stat(filepath.Join(data, rel)); err != nil {
				t.Errorf("Raw read %s is gone: %v", rel, err)
			}
		}
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		if len(set.Labels) != 3 {
			t.Fatalf("loaded %d labelled pieces, want 3", len(set.Labels))
		}
		if a1 := pieceByName(t, set.Labels, "A1"); a1.Labels[content.Opening] != "teaser" || a1.Path != second.PiecesPath {
			t.Fatalf("A1 opening %q from %s, want the later registration's teaser", a1.Labels[content.Opening], a1.Path)
		}
	})

	t.Run("an unknown value writes nothing", func(t *testing.T) {
		data := t.TempDir()
		bad := writeTemp(t, "pieces.json", strings.Replace(string(readFile(t, piecesPath)), `"whiteboard"`, `"greenscreen"`, 1))
		_, err := Register(data, bad, labelsPath, now)
		if err == nil || !strings.Contains(err.Error(), "A2") || !strings.Contains(err.Error(), "look") || !strings.Contains(err.Error(), "greenscreen") {
			t.Fatalf("got %v", err)
		}
		entries, _ := os.ReadDir(data)
		if len(entries) != 0 {
			t.Fatalf("data has %d entries after a refused registration", len(entries))
		}
	})
}

func TestLoadLabels(t *testing.T) {
	t.Run("a link in pieces.json sets the Post's link like ca read --url", func(t *testing.T) {
		data := t.TempDir()
		if _, _, err := ImportSheet(data, sheetPath, "t01", now); err != nil {
			t.Fatal(err)
		}
		if _, err := Register(data, piecesPath, labelsPath, now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		url := func(set Set, id content.PostID) string {
			for _, p := range set.Posts {
				if p.ID == id {
					return p.URL
				}
			}
			t.Fatalf("no Post %s", id)
			return ""
		}
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := url(set, "t01-A1-tiktok"); got != "https://example.com/tiktok/a1-pieces" {
			t.Fatalf("A1 tiktok %q, want the pieces.json link over the sheet's", got)
		}
		if got := url(set, "t01-A3-youtube"); got != "https://example.com/youtube/a3" {
			t.Fatalf("A3 youtube %q, want a Post made from its pieces.json link", got)
		}
		if len(set.Posts) != 7 {
			t.Fatalf("%d posts, want the sheet's 6 and A3 youtube", len(set.Posts))
		}

		later := entry(10, time.Date(2026, 1, 9, 17, 0, 0, 0, content.Pacific))
		later.URL = "https://example.com/tiktok/a1-reup"
		if _, err := WriteManual(data, later, now.Add(2*time.Minute)); err != nil {
			t.Fatal(err)
		}
		if set, err = Load(data); err != nil {
			t.Fatal(err)
		}
		if got := url(set, "t01-A1-tiktok"); got != later.URL {
			t.Fatalf("A1 tiktok %q, want the later ca read --url link", got)
		}
	})

	t.Run("an unchanged link in a later registration keeps a later ca read --url", func(t *testing.T) {
		data := t.TempDir()
		if _, _, err := ImportSheet(data, sheetPath, "t01", now); err != nil {
			t.Fatal(err)
		}
		if _, err := Register(data, piecesPath, labelsPath, now.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
		fix := entry(10, time.Date(2026, 1, 9, 17, 0, 0, 0, content.Pacific))
		fix.URL = "https://example.com/tiktok/a1-reup"
		if _, err := WriteManual(data, fix, now.Add(2*time.Minute)); err != nil {
			t.Fatal(err)
		}
		relabelled := writeTemp(t, "pieces.json", strings.Replace(string(readFile(t, piecesPath)), `"opening": "question"`, `"opening": "teaser"`, 1))
		if _, err := Register(data, relabelled, labelsPath, now.Add(3*time.Minute)); err != nil {
			t.Fatal(err)
		}
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range set.Posts {
			if p.ID == "t01-A1-tiktok" && p.URL != fix.URL {
				t.Fatalf("url %q, want the ca read --url fix; the relabel did not change the link", p.URL)
			}
		}
	})

	t.Run("a registration in the fall-back hour keeps its true time", func(t *testing.T) {
		data := t.TempDir()
		if _, _, err := ImportSheet(data, sheetPath, "t01", now); err != nil {
			t.Fatal(err)
		}
		fix := entry(10, time.Date(2026, 1, 9, 17, 0, 0, 0, content.Pacific))
		fix.URL = "https://example.com/tiktok/a1-reup"
		fixedAt := time.Date(2026, 11, 1, 8, 50, 0, 0, time.UTC)
		if _, err := WriteManual(data, fix, fixedAt); err != nil {
			t.Fatal(err)
		}
		registeredAt := time.Date(2026, 11, 1, 9, 20, 0, 0, time.UTC)
		if got := registeredAt.In(content.Pacific).Format("15:04 MST"); got != "01:20 PST" {
			t.Fatalf("registration at %s, want the second 01:20 of the fall-back night", got)
		}
		r, err := Register(data, piecesPath, labelsPath, registeredAt)
		if err != nil {
			t.Fatal(err)
		}
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		if a1 := pieceByName(t, set.Labels, "A1"); !a1.RegisteredAt.Equal(registeredAt) {
			t.Fatalf("registered at %v from %s, want %v", a1.RegisteredAt.UTC(), r.PiecesPath, registeredAt)
		}
		for _, p := range set.Posts {
			if p.ID == "t01-A1-tiktok" && p.URL != "https://example.com/tiktok/a1-pieces" {
				t.Fatalf("url %q, want the registration's link: it came after the --url fix", p.URL)
			}
		}
	})

	t.Run("a Post from an earlier registration stays", func(t *testing.T) {
		data := t.TempDir()
		if _, err := Register(data, piecesPath, labelsPath, now); err != nil {
			t.Fatal(err)
		}
		if _, err := WriteManual(data, Entry{Piece: "t01-A3", Platform: content.YouTube, ReadAt: now.Add(time.Hour), Source: content.Manual, Numbers: entry(5, now).Numbers}, now.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		dropped := writeTemp(t, "pieces.json", strings.Replace(string(readFile(t, piecesPath)), `"youtube": "https://example.com/youtube/a3"`, ``, 1))
		if _, err := Register(data, dropped, labelsPath, now.Add(2*time.Hour)); err != nil {
			t.Fatal(err)
		}
		set, err := Load(data)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range set.Posts {
			if p.ID == "t01-A3-youtube" {
				return
			}
		}
		t.Fatal("a Post with a read vanished when a later pieces.json left its link out")
	})

	t.Run("refuses a pieces.json without its labels.yaml", func(t *testing.T) {
		data := t.TempDir()
		r, err := Register(data, piecesPath, labelsPath, now)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Join(data, r.LabelsPath)); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(data); err == nil {
			t.Fatal("loaded a pieces.json with no labels.yaml beside it")
		}
	})
}

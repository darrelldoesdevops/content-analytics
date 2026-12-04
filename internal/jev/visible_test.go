package jev

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestVisibleMatchesPRBody(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "prbody", "shown.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ Body, Shown string }
	if err := json.Unmarshal(b, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) == 0 {
		t.Fatal("testdata/prbody/shown.json holds no cases")
	}
	for _, c := range cases {
		if got := visible(c.Body); got != c.Shown {
			t.Errorf("visible(%q) = %q, want %q, as .github/scripts/pr_body.py shows it", c.Body, got, c.Shown)
		}
	}
}

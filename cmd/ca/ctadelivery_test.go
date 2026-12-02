package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestCTADelivery(t *testing.T) {
	day := time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)
	data := t.TempDir()
	mustCa(t, day, "register", "../../testdata/t04", "--labels", "../../testdata/labels.yaml", "--data", data)

	t.Run("ca show prints it beside the other Labels", func(t *testing.T) {
		lineWith(t, mustCa(t, day, "show", "t04-C3", "--data", data), "cta", "delivery", "spoken-and-card")
		lineWith(t, mustCa(t, day, "show", "t04-C5", "--data", data), "cta", "delivery", "unlabelled")
	})

	t.Run("ca serve returns it, or null when unlabelled", func(t *testing.T) {
		s := served{t, data}
		want(t, s.ok(day, "/api/pieces/t04-C1"), "labels.cta_delivery", "spoken")
		if c5 := s.ok(day, "/api/pieces/t04-C5"); field(t, c5, "labels.cta_delivery") != nil {
			t.Errorf("C5 cta_delivery %v, want null", field(t, c5, "labels.cta_delivery"))
		}
	})

	t.Run("an unknown value stops the Batch", func(t *testing.T) {
		b, err := os.ReadFile("../../testdata/t04/pieces.json")
		if err != nil {
			t.Fatal(err)
		}
		pieces := filepath.Join(t.TempDir(), "pieces.json")
		if err := os.WriteFile(pieces, []byte(strings.Replace(string(b), `"none"`, `"caption-only"`, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		_, err = ca(t, day, "register", pieces, "--labels", "../../testdata/labels.yaml", "--data", t.TempDir())
		if err == nil || !strings.Contains(err.Error(), `cta_delivery "caption-only"`) {
			t.Fatalf("register said %v", err)
		}
	})
}

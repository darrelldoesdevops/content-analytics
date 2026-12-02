package raw

import (
	"strings"
	"testing"
	"time"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

const ctaPiecesPath = "../../testdata/t04/pieces.json"

const ctaBlock = "cta_delivery:\n  spoken: []\n  card: []\n  spoken-and-card: []\n  none: []\n"

func TestCTADelivery(t *testing.T) {
	registered := time.Date(2026, 1, 20, 9, 0, 0, 0, content.Pacific)

	t.Run("reads each value and leaves a missing one unlabelled", func(t *testing.T) {
		_, pieces, err := ParsePieces(readFile(t, ctaPiecesPath), vocabulary(t), "pieces.json", registered)
		if err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]string{"C1": "spoken", "C2": "card", "C3": "spoken-and-card", "C4": "none"} {
			if got := pieceByName(t, pieces, name).Labels[content.CTADelivery]; got != want {
				t.Errorf("%s cta_delivery %q, want %q", name, got, want)
			}
		}
		if v, ok := pieceByName(t, pieces, "C5").Labels[content.CTADelivery]; ok {
			t.Errorf("C5 cta_delivery %q, want unlabelled", v)
		}
	})

	t.Run("an unknown value stops the Batch", func(t *testing.T) {
		b := strings.Replace(string(readFile(t, ctaPiecesPath)), `"card"`, `"caption-only"`, 1)
		_, _, err := ParsePieces([]byte(b), vocabulary(t), "pieces.json", registered)
		if err == nil {
			t.Fatal("an unknown cta_delivery was accepted")
		}
		for _, want := range []string{"C2", "cta_delivery", `"caption-only"`} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q does not name %s", err, want)
			}
		}
	})

	t.Run("a labels.yaml from before the dimension still reads", func(t *testing.T) {
		older := strings.Replace(string(readFile(t, labelsPath)), ctaBlock, "", 1)
		if older == string(readFile(t, labelsPath)) {
			t.Fatal("testdata/labels.yaml has no cta_delivery block to remove")
		}
		v, err := ParseVocabulary([]byte(older), "labels.yaml")
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := ParsePieces(readFile(t, piecesPath), v, "pieces.json", registered); err != nil {
			t.Fatalf("t01 against the older labels.yaml: %v", err)
		}
		if _, _, err := ParsePieces(readFile(t, ctaPiecesPath), v, "pieces.json", registered); err == nil {
			t.Fatal("a cta_delivery value was accepted against a labels.yaml without the dimension")
		}
	})

	t.Run("an empty dimension is still refused", func(t *testing.T) {
		emptied := strings.Replace(string(readFile(t, labelsPath)), ctaBlock, "cta_delivery: {}\n", 1)
		if _, err := ParseVocabulary([]byte(emptied), "labels.yaml"); err == nil {
			t.Fatal("an empty cta_delivery was accepted")
		}
	})
}

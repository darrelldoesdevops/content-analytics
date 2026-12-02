package content

import (
	"os"
	"strings"
	"testing"
)

func glossaryEntry(t *testing.T, term string) string {
	t.Helper()
	b, err := os.ReadFile("../../GLOSSARY.md")
	if err != nil {
		t.Fatal(err)
	}
	_, entry, ok := strings.Cut(string(b), "**"+term+"**:\n")
	if !ok {
		t.Fatalf("GLOSSARY.md has no **%s** entry", term)
	}
	entry, _, _ = strings.Cut(entry, "\n\n")
	return strings.Join(strings.Fields(entry), " ")
}

func TestVocabularyInGlossary(t *testing.T) {
	units := glossaryEntry(t, "Unit")
	for _, u := range Units() {
		if !strings.Contains(units, "`"+u.String()+"`") {
			t.Errorf("unit %q is not in GLOSSARY.md's Unit entry: %s", u, units)
		}
	}
	reasons := glossaryEntry(t, "Missing reason")
	for _, r := range MissingReasons() {
		if !strings.Contains(reasons, "`"+r.String()+"`") {
			t.Errorf("missing reason %q is not in GLOSSARY.md's Missing reason entry: %s", r, reasons)
		}
	}
}

func TestParseUnit(t *testing.T) {
	for _, u := range Units() {
		if got, err := ParseUnit(u.String()); err != nil || got != u {
			t.Errorf("ParseUnit(%q) = %v, %v", u, got, err)
		}
	}
	for _, s := range []string{"", "as read", "Percent", "minutes"} {
		if _, err := ParseUnit(s); err == nil {
			t.Errorf("ParseUnit(%q) accepted a unit outside the list", s)
		}
	}
}

func TestVocabularyHasNoBlankOrRepeat(t *testing.T) {
	seen := map[string]bool{}
	for _, u := range Units() {
		if u.String() == "" || seen[u.String()] {
			t.Errorf("unit %q is blank or repeated", u)
		}
		seen[u.String()] = true
	}
	seen = map[string]bool{}
	for _, r := range MissingReasons() {
		if r.String() == "" || seen[r.String()] {
			t.Errorf("missing reason %q is blank or repeated", r)
		}
		seen[r.String()] = true
	}
	if MissingPastLimit.String() != string(PastLimit) {
		t.Errorf("past limit reads %q as a reason and %q as a Timing", MissingPastLimit, PastLimit)
	}
}

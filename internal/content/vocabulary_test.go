package content

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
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

func TestVocabularyMadeOnlyByTheList(t *testing.T) {
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	makers := map[string]string{"Unit": "listUnit", "MissingReason": "listReason"}
	fset := token.NewFileSet()
	checked := 0
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		checked++
		listed := map[ast.Node]bool{}
		for _, d := range f.Decls {
			if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.VAR && name == "vocabulary.go" {
				ast.Inspect(g, func(n ast.Node) bool {
					listed[n] = true
					return true
				})
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if fn, ok := n.(*ast.FuncDecl); ok && name == "vocabulary.go" && (fn.Name.Name == "listUnit" || fn.Name.Name == "listReason" || fn.Name.Name == "RefusedBy") {
				return false
			}
			switch n := n.(type) {
			case *ast.CompositeLit:
				if id, ok := n.Type.(*ast.Ident); ok && makers[id.Name] != "" && len(n.Elts) > 0 {
					t.Errorf("%s: a %s is made only by %s, which adds it to the list", fset.Position(n.Pos()), id.Name, makers[id.Name])
				}
			case *ast.CallExpr:
				id, ok := n.Fun.(*ast.Ident)
				if !ok {
					return true
				}
				if makers[id.Name] != "" {
					t.Errorf("%s: no conversion to %s; it is made only by %s", fset.Position(n.Pos()), id.Name, makers[id.Name])
				}
				if (id.Name == "listUnit" || id.Name == "listReason") && !listed[n] {
					t.Errorf("%s: %s is called only in vocabulary.go's package-level var blocks", fset.Position(n.Pos()), id.Name)
				}
			}
			return true
		})
	}
	if checked < 3 {
		t.Fatalf("checked only %d files", checked)
	}
}

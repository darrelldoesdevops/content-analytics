package page

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/content"
)

func TestMissingReasonsDocumented(t *testing.T) {
	f, err := parser.ParseFile(token.NewFileSet(), "page.go", nil, parser.PackageClauseOnly|parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.Join(strings.Fields(f.Doc.Text()), " ")
	passOnly := content.MissingNeverRead
	for _, r := range content.MissingReasons() {
		if r != passOnly && !strings.Contains(doc, `"`+r.String()+`"`) {
			t.Errorf("missing reason %q is not in the package doc: %s", r, doc)
		}
	}

	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if s, ok := n.(*ast.SelectorExpr); ok && s.Sel.Name == "MissingNeverRead" {
				t.Errorf("%s: the page says %q for a source never read; %q is ca pass's word", fset.Position(s.Pos()), content.MissingNotYetRead, passOnly)
			}
			return true
		})
	}
}

package page

import (
	"go/parser"
	"go/token"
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
	for _, r := range content.MissingReasons() {
		if !strings.Contains(doc, `"`+r.String()+`"`) {
			t.Errorf("missing reason %q is not in the package doc: %s", r, doc)
		}
	}
}

package lint

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

func TestRefusedOnlyForCheckoutDays(t *testing.T) {
	const allowed = "internal/page/home.go checkoutPace"
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	checked := 0
	var calls []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || name == "data" || rel == "internal/content") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		checked++
		for _, decl := range f.Decls {
			where := rel
			if fn, ok := decl.(*ast.FuncDecl); ok {
				where += " " + fn.Name.Name
			}
			ast.Inspect(decl, func(n ast.Node) bool {
				if s, ok := n.(*ast.SelectorExpr); ok && s.Sel.Name == "RefusedBy" {
					calls = append(calls, where)
					if where != allowed {
						t.Errorf("%s: content.RefusedBy carries Vercel's own words for a refused checkout day, only in %s; use a fixed content.Missing... reason", fset.Position(s.Pos()), allowed)
					}
				}
				return true
			})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 5 {
		t.Fatalf("checked only %d Go files; the walk is not reaching the module", checked)
	}
	if len(calls) != 1 {
		t.Errorf("content.RefusedBy is used %d times (%v); want once, in %s", len(calls), calls, allowed)
	}
}

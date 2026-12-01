package content

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strings"
	"testing"
)

// TestNoMetricCanDefaultToZero is a lint over every Go file in the module. A
// metric must never live in a plain number field (Views int64) or in a map
// keyed by Metric (m["views"] gives 0 when unread). Use Numbers, whose Get
// says whether the number was read, or a pointer.
func TestNoMetricCanDefaultToZero(t *testing.T) {
	root := filepath.Join("..", "..")
	fset := token.NewFileSet()
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || name == "data") {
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
		for _, finding := range zeroDefaults(fset, f) {
			t.Error(finding)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if checked < 5 {
		t.Fatalf("checked only %d Go files; the walk is not reaching the module", checked)
	}
}

func TestTheZeroDefaultLintCatchesBothShapes(t *testing.T) {
	src := `package bad
type Row struct {
	Views int64
	AverageWatchSeconds float64
	Title string
}
var seen = map[content.Metric]float64{}
`
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "bad.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := zeroDefaults(fset, f); len(got) != 3 {
		t.Fatalf("want 3 findings (Views, AverageWatchSeconds, the map), got %d: %v", len(got), got)
	}
}

func zeroDefaults(fset *token.FileSet, f *ast.File) []string {
	metricNames := map[string]bool{}
	for _, m := range Metrics() {
		metricNames[squash(string(m.Name))] = true
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.TypeSpec:
			return n.Name.Name != "Numbers"
		case *ast.FuncDecl:
			return !isNumbersMethod(n)
		case *ast.Field:
			if !isPlainNumber(n.Type) {
				return true
			}
			for _, name := range n.Names {
				if metricNames[squash(name.Name)] {
					out = append(out, fset.Position(name.Pos()).String()+": field "+name.Name+" holds a metric as a plain number, which reads as 0 when missing")
				}
			}
		case *ast.MapType:
			if isMetric(n.Key) && isPlainNumber(n.Value) {
				out = append(out, fset.Position(n.Pos()).String()+": a map from Metric to a number gives 0 for a missing metric; use content.Numbers")
			}
		}
		return true
	})
	return out
}

func isNumbersMethod(fn *ast.FuncDecl) bool {
	if fn.Recv == nil || len(fn.Recv.List) != 1 {
		return false
	}
	t := fn.Recv.List[0].Type
	if star, ok := t.(*ast.StarExpr); ok {
		t = star.X
	}
	id, ok := t.(*ast.Ident)
	return ok && id.Name == "Numbers"
}

func squash(s string) string { return strings.ToLower(strings.ReplaceAll(s, "_", "")) }

func isPlainNumber(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	if !ok {
		return false
	}
	switch id.Name {
	case "int", "int8", "int16", "int32", "int64", "uint", "uint8", "uint16", "uint32", "uint64", "float32", "float64":
		return true
	}
	return false
}

func isMetric(e ast.Expr) bool {
	switch k := e.(type) {
	case *ast.Ident:
		return k.Name == "Metric"
	case *ast.SelectorExpr:
		return k.Sel.Name == "Metric"
	}
	return false
}

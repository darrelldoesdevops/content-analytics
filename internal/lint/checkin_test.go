package lint

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var (
	hoursArithmetic = regexp.MustCompile(`\b(limit|age)_hours\s*(\+|-|\*|/|\|\|)|(\+|-|\*|/|\|\|)\s*(\w+\.)?(limit|age)_hours\b`)
	limitColumn     = regexp.MustCompile(`\blimit_hours\b`)
	spanCalls       = map[string]bool{"SpanFrom": true, "SpanDue": true, "CountedSince": true}
)

func TestCheckInRuleStaysInContent(t *testing.T) {
	t.Run("the module has no other copy", func(t *testing.T) {
		root := filepath.Join("..", "..")
		fset := token.NewFileSet()
		checked := 0
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, _ := filepath.Rel(root, path)
			rel = filepath.ToSlash(rel)
			if d.IsDir() {
				name := d.Name()
				if path != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || name == "data" || rel == "internal/content" || rel == "internal/lint") {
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
			for _, copied := range checkInCopies(fset, f, rel) {
				t.Error(copied)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if checked < 5 {
			t.Fatalf("checked only %d Go files; the walk is not reaching the module", checked)
		}
	})

	for _, c := range []struct {
		name, path, src string
		copies          int
	}{
		{"store inserts the hours", "internal/store/store.go", "package store\n\nconst q = `INSERT INTO check_ins (name, age_hours, limit_hours) VALUES (?, ?, ?)`\n", 0},
		{"store orders by age", "internal/store/query.go", "package store\n\nconst q = `SELECT 1 FROM check_ins c ORDER BY c.age_hours`\n", 0},
		{"a numbers age column", "cmd/ca/main.go", "package main\n\nconst q = `SELECT age_hours FROM numbers`\n", 0},
		{"limit arithmetic in SQL", "cmd/ca/main.go", "package main\n\nconst q = `SELECT strftime('%s', o.due_at, (c.limit_hours - c.age_hours) || ' hours')`\n", 2},
		{"age arithmetic in the store", "internal/store/query.go", "package store\n\nconst q = `SELECT due_at + age_hours FROM observations`\n", 1},
		{"reading the limit outside the store", "internal/page/home.go", "package page\n\nconst q = `SELECT limit_hours FROM check_ins`\n", 1},
		{"a zero origin", "internal/page/home.go", "package page\n\nfunc f() { _ = c.SpanFrom(time.Time{}).Limit }\n", 1},
		{"a zero due", "internal/pass/pass.go", "package pass\n\nfunc f() { _ = c.SpanDue(time.Time{}) }\n", 1},
		{"a zero now", "internal/instagram/instagram.go", "package instagram\n\nfunc f() { _ = content.CountedSince(time.Time{}) }\n", 1},
		{"a real origin", "internal/pass/pass.go", "package pass\n\nfunc f() { _ = c.SpanFrom(*origin).Counts(now) }\n", 0},
		{"an embedded Check-in", "internal/page/home.go", "package page\n\ntype wrapped struct{ content.CheckIn }\n", 1},
		{"an embedded Check-in pointer", "internal/page/home.go", "package page\n\ntype wrapped struct{ *content.CheckIn }\n", 1},
		{"a named Check-in field", "internal/pass/pass.go", "package pass\n\ntype Due struct{ CheckIn content.CheckIn }\n", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, c.path, c.src, 0)
			if err != nil {
				t.Fatal(err)
			}
			if got := checkInCopies(fset, f, c.path); len(got) != c.copies {
				t.Fatalf("got %d copies, want %d: %q", len(got), c.copies, got)
			}
		})
	}
}

func checkInCopies(fset *token.FileSet, f *ast.File, rel string) []string {
	var out []string
	report := func(n ast.Node, what string) {
		out = append(out, fmt.Sprintf("%s: %s; when a read counts for a Check-in is worked out only in internal/content (#86)", fset.Position(n.Pos()), what))
	}
	inStore := strings.HasPrefix(rel, "internal/store/")
	ast.Inspect(f, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.BasicLit:
			if n.Kind != token.STRING {
				return true
			}
			s, err := strconv.Unquote(n.Value)
			if err != nil {
				s = n.Value
			}
			for range hoursArithmetic.FindAllString(s, -1) {
				report(n, "SQL works out a Check-in's limit from age_hours or limit_hours")
			}
			if !inStore && limitColumn.MatchString(s) {
				report(n, "SQL outside internal/store reads check_ins.limit_hours")
			}
		case *ast.CallExpr:
			sel, ok := n.Fun.(*ast.SelectorExpr)
			if !ok || !spanCalls[sel.Sel.Name] {
				return true
			}
			for _, arg := range n.Args {
				if isZeroTime(arg) {
					report(n, sel.Sel.Name+"(time.Time{}) turns a Check-in's age or limit into a duration")
				}
			}
		case *ast.StructType:
			for _, field := range n.Fields.List {
				if len(field.Names) == 0 && isCheckIn(field.Type) {
					report(field, "embedding content.CheckIn reaches its age and limit through promoted methods")
				}
			}
		}
		return true
	})
	return out
}

func isZeroTime(e ast.Expr) bool {
	lit, ok := e.(*ast.CompositeLit)
	return ok && len(lit.Elts) == 0 && isSelector(lit.Type, "time", "Time")
}

func isCheckIn(e ast.Expr) bool {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	return isSelector(e, "content", "CheckIn")
}

func isSelector(e ast.Expr, pkg, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != name {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	return ok && id.Name == pkg
}

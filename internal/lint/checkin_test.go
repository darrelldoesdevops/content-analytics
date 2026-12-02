package lint

import (
	"fmt"
	"go/ast"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

var (
	hoursArithmetic = regexp.MustCompile(`\b(limit|age)_hours\s*(\+|-|\*|/|\|\|)|(\+|-|\*|/|\|\|)\s*(\w+\.)?(limit|age)_hours\b`)
	limitColumn     = regexp.MustCompile(`\blimit_hours\b`)
	spanCalls       = map[string]bool{"SpanFrom": true, "SpanDue": true, "CountedSince": true}
	checkInExempt   = []string{contentPkg, "internal/lint"}
)

func TestCheckInRuleStaysInContent(t *testing.T) {
	t.Run("the module has no other copy", func(t *testing.T) {
		for _, f := range moduleFiles(t).files {
			if !slices.Contains(checkInExempt, f.pkg) {
				for _, copied := range checkInCopies(f) {
					t.Error(copied)
				}
			}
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
		{"a zero origin", "internal/page/home.go", `package page
import ("time"; CONTENT)
func f(c content.CheckIn) time.Time { return c.SpanFrom(time.Time{}).Limit }`, 1},
		{"a zero due", "internal/pass/pass.go", `package pass
import ("time"; CONTENT)
func f(c content.CheckIn) content.Span { return c.SpanDue(time.Time{}) }`, 1},
		{"a zero now", "internal/instagram/instagram.go", `package instagram
import ("time"; CONTENT)
func f() time.Time { return content.CountedSince(time.Time{}) }`, 1},
		{"a real origin", "internal/pass/pass.go", `package pass
import ("time"; CONTENT)
func f(c content.CheckIn, origin *time.Time, now time.Time) bool { return c.SpanFrom(*origin).Counts(now) }`, 0},
		{"an embedded Check-in", "internal/page/home.go", `package page
import CONTENT
type wrapped struct{ content.CheckIn }`, 1},
		{"an embedded Check-in pointer", "internal/page/home.go", `package page
import CONTENT
type wrapped struct{ *content.CheckIn }`, 1},
		{"a named Check-in field", "internal/pass/pass.go", `package pass
import CONTENT
type Due struct{ CheckIn content.CheckIn }`, 0},
		{"an embedded Check-in through a renamed import", "internal/page/home.go", `package page
import c CONTENT
type wrapped struct{ c.CheckIn }`, 1},
		{"an embedded Check-in through an alias", "internal/page/home.go", `package page
import CONTENT
type checkIn = content.CheckIn
type wrapped struct{ checkIn }`, 1},
		{"a zero due through renamed imports", "internal/pass/pass.go", `package pass
import (t "time"; c CONTENT)
func f(ci c.CheckIn) c.Span { return ci.SpanDue(t.Time{}) }`, 1},
		{"a zero due through a dot import", "internal/pass/pass.go", `package pass
import ("time"; . CONTENT)
func f(c CheckIn) Span { return c.SpanDue(time.Time{}) }`, 1},
		{"a zero origin through a method expression", "internal/pass/pass.go", `package pass
import ("time"; CONTENT)
func f(c content.CheckIn) content.Span { return content.CheckIn.SpanFrom(c, time.Time{}) }`, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := snippet(t, c.path, c.src)
			if got := checkInCopies(f); len(got) != c.copies {
				t.Fatalf("got %d copies, want %d: %q", len(got), c.copies, got)
			}
		})
	}
}

func checkInCopies(f goFile) []string {
	var out []string
	report := func(n ast.Node, what string) {
		out = append(out, fmt.Sprintf("%s: %s; when a read counts for a Check-in is worked out only in internal/content (#86)", f.fset.Position(n.Pos()), what))
	}
	inStore := strings.HasPrefix(f.rel, "internal/store/")
	ast.Inspect(f.file, func(n ast.Node) bool {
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
			fn := callee(f.info, n.Fun)
			if fn == nil || !spanCalls[fn.Name()] || !isObject(fn, contentPkg, fn.Name()) {
				return true
			}
			for _, arg := range n.Args {
				if lit, ok := ast.Unparen(arg).(*ast.CompositeLit); ok && len(lit.Elts) == 0 && isNamed(f.info.TypeOf(lit), "time", "Time") {
					report(n, fn.Name()+"(time.Time{}) turns a Check-in's age or limit into a duration")
				}
			}
		case *ast.StructType:
			for _, field := range n.Fields.List {
				if len(field.Names) == 0 && isNamed(f.info.TypeOf(field.Type), contentPkg, "CheckIn") {
					report(field, "embedding content.CheckIn reaches its age and limit through promoted methods")
				}
			}
		}
		return true
	})
	return out
}

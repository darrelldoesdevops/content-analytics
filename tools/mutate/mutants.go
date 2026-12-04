package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
)

type mutant struct {
	file, pkg string
	line, col int
	change    string
	from, to  string
	src       []byte
}

func (m mutant) String() string {
	if m.to == "" {
		return fmt.Sprintf("%s:%d:%d: %s: removed `%s`", m.file, m.line, m.col, m.change, m.from)
	}
	return fmt.Sprintf("%s:%d:%d: %s: `%s` became `%s`", m.file, m.line, m.col, m.change, m.from, m.to)
}

var changes = []string{"boundary", "negation", "arithmetic", "logical", "operand", "not", "incdec", "remove"}

type swap struct {
	change string
	to     token.Token
}

var binarySwaps = map[token.Token][]swap{
	token.LSS:  {{"boundary", token.LEQ}, {"negation", token.GEQ}},
	token.LEQ:  {{"boundary", token.LSS}, {"negation", token.GTR}},
	token.GTR:  {{"boundary", token.GEQ}, {"negation", token.LEQ}},
	token.GEQ:  {{"boundary", token.GTR}, {"negation", token.LSS}},
	token.EQL:  {{"negation", token.NEQ}},
	token.NEQ:  {{"negation", token.EQL}},
	token.ADD:  {{"arithmetic", token.SUB}},
	token.SUB:  {{"arithmetic", token.ADD}},
	token.MUL:  {{"arithmetic", token.QUO}},
	token.QUO:  {{"arithmetic", token.MUL}},
	token.REM:  {{"arithmetic", token.MUL}},
	token.LAND: {{"logical", token.LOR}},
	token.LOR:  {{"logical", token.LAND}},
}

var exception = regexp.MustCompile(`^//nomutant:([a-z]+(?:,[a-z]+)*)[ \t]+\S`)

const exceptionHelp = "end the mutated line with //nomutant:<change>[,<change>] <why the change is harmless>"

type generator struct {
	fset    *token.FileSet
	tf      *token.File
	name    string
	src     []byte
	changed map[int]bool
	excused map[int][]string
	out     []mutant
	skipped int
}

func mutants(name string, src []byte, changed map[int]bool) (ms []mutant, excused int, err error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, parser.ParseComments)
	if err != nil {
		return nil, 0, err
	}
	if ast.IsGenerated(f) {
		return nil, 0, nil
	}
	g := &generator{fset: fset, tf: fset.File(f.Pos()), name: name, src: src, changed: changed}
	if g.excused, err = exceptions(fset, f, src); err != nil {
		return nil, 0, err
	}
	ast.Inspect(f, g.visit)
	return g.out, g.skipped, nil
}

func exceptions(fset *token.FileSet, f *ast.File, src []byte) (map[int][]string, error) {
	out := map[int][]string{}
	var bad []string
	for _, group := range f.Comments {
		for _, c := range group.List {
			if !strings.HasPrefix(strings.TrimSpace(strings.TrimPrefix(c.Text, "//")), "nomutant") {
				continue
			}
			p := fset.Position(c.Pos())
			code := strings.TrimSpace(string(src[p.Offset-p.Column+1 : p.Offset]))
			m := exception.FindStringSubmatch(c.Text)
			if m == nil || code == "" {
				bad = append(bad, fmt.Sprintf("%s:%d: %s", p.Filename, p.Line, exceptionHelp))
				continue
			}
			for _, change := range strings.Split(m[1], ",") {
				if !slices.Contains(changes, change) {
					bad = append(bad, fmt.Sprintf("%s:%d: no change is called %q; the changes are %s", p.Filename, p.Line, change, strings.Join(changes, ", ")))
				}
				out[p.Line] = append(out[p.Line], change)
			}
		}
	}
	if len(bad) > 0 {
		return nil, fmt.Errorf("%s", strings.Join(bad, "\n"))
	}
	return out, nil
}

func (g *generator) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.BinaryExpr:
		g.binary(n)
	case *ast.UnaryExpr:
		if n.Op == token.NOT {
			g.add("not", n.OpPos, n.OpPos, n.X.Pos(), "", n)
		}
	case *ast.IncDecStmt:
		to := map[token.Token]string{token.INC: "--", token.DEC: "++"}[n.Tok]
		g.add("incdec", n.TokPos, n.TokPos, n.TokPos+2, to, n)
	case *ast.BlockStmt:
		g.removals(n.List)
	case *ast.CaseClause:
		g.removals(n.Body)
	case *ast.CommClause:
		g.removals(n.Body)
	}
	return true
}

func (g *generator) binary(n *ast.BinaryExpr) {
	if n.Op == token.ADD && (isString(n.X) || isString(n.Y)) {
		return
	}
	for _, s := range binarySwaps[n.Op] {
		g.add(s.change, n.OpPos, n.OpPos, n.OpPos+token.Pos(len(n.Op.String())), s.to.String(), n)
	}
	keep := map[token.Token]string{token.LAND: "true", token.LOR: "false"}[n.Op]
	if keep == "" {
		return
	}
	if x, ok := ast.Unparen(n.X).(*ast.BinaryExpr); !ok || x.Op != n.Op {
		g.add("operand", n.X.Pos(), n.X.Pos(), n.X.End(), keep, n)
	}
	g.add("operand", n.Y.Pos(), n.Y.Pos(), n.Y.End(), keep, n)
}

func isString(e ast.Expr) bool {
	lit, ok := ast.Unparen(e).(*ast.BasicLit)
	return ok && lit.Kind == token.STRING
}

func (g *generator) removals(list []ast.Stmt) {
	for _, s := range list {
		switch s := s.(type) {
		case *ast.ExprStmt:
			if _, ok := s.X.(*ast.CallExpr); ok {
				g.add("remove", s.Pos(), s.Pos(), s.End(), "", s)
			}
		case *ast.AssignStmt:
			if s.Tok != token.DEFINE && slices.ContainsFunc(s.Lhs, notBlank) {
				g.add("remove", s.Pos(), s.Pos(), s.End(), "", s)
			}
		case *ast.BranchStmt:
			if s.Tok == token.CONTINUE || s.Tok == token.BREAK {
				g.add("remove", s.Pos(), s.Pos(), s.End(), "", s)
			}
		}
	}
}

func notBlank(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return !ok || id.Name != "_"
}

func (g *generator) add(change string, at, start, end token.Pos, repl string, shown ast.Node) {
	line := g.fset.Position(at).Line
	if !g.changed[line] {
		return
	}
	if slices.Contains(g.excused[line], change) {
		g.skipped++
		return
	}
	s, e := g.tf.Offset(start), g.tf.Offset(end)
	src := make([]byte, 0, len(g.src)+len(repl))
	src = append(append(append(src, g.src[:s]...), repl...), g.src[e:]...)
	ns := g.tf.Offset(shown.Pos())
	from, to := excerpt(string(g.src[ns:g.tf.Offset(shown.End())]), s-ns, e-ns, repl)
	if change == "remove" {
		to = ""
	}
	p := g.fset.Position(at)
	g.out = append(g.out, mutant{file: g.name, line: p.Line, col: p.Column, change: change, from: from, to: to, src: src})
}

func excerpt(text string, s, e int, repl string) (from, to string) {
	lo, hi, pre, post := 0, len(text), "", ""
	if len(text) > 100 {
		lo, hi = max(0, s-40), min(len(text), e+40)
	}
	if lo > 0 {
		pre = "..."
	}
	if hi < len(text) {
		post = "..."
	}
	return pre + oneLine(text[lo:hi]) + post, pre + oneLine(text[lo:s]+repl+text[e:hi]) + post
}

func oneLine(s string) string {
	return strings.ToValidUTF8(strings.Join(strings.Fields(s), " "), "")
}

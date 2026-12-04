package main

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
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

var changes = []string{"boundary", "negation", "arithmetic", "logical", "operand", "not", "condition", "incdec", "remove", "return", "constant"}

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

var zeros = map[string]string{
	"bool": "false", "string": `""`, "error": "nil", "any": "nil",
	"int": "0", "int8": "0", "int16": "0", "int32": "0", "int64": "0",
	"uint": "0", "uint8": "0", "uint16": "0", "uint32": "0", "uint64": "0", "uintptr": "0",
	"float32": "0", "float64": "0", "complex64": "0", "complex128": "0", "byte": "0", "rune": "0",
}

var exception = regexp.MustCompile(`^//nomutant:([a-z]+(?:,[a-z]+)*)[ \t]+(.*)$`)

const exceptionHelp = "end the mutated line with //nomutant:<change>[,<change>] <why the change is harmless, in at least two words>"

type edit struct {
	start, end token.Pos
	text       string
}

type generator struct {
	fset    *token.FileSet
	tf      *token.File
	name    string
	src     []byte
	changed map[int]bool
	excused map[int][]string
	made    map[int][]string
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
		return nil, 0, errGenerated
	}
	g := &generator{fset: fset, tf: fset.File(f.Pos()), name: name, src: src, changed: changed, made: map[int][]string{}}
	if g.excused, err = exceptions(fset, f, src); err != nil {
		return nil, 0, err
	}
	ast.Inspect(f, g.visit)
	if err := g.unusedExceptions(); err != nil {
		return nil, 0, err
	}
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
			if m == nil || code == "" || words(m[2]) < 2 {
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

func words(reason string) int {
	return len(slices.DeleteFunc(strings.Fields(reason), func(w string) bool {
		return !strings.ContainsFunc(w, unicode.IsLetter)
	}))
}

func (g *generator) unusedExceptions() error {
	var bad []string
	for line, excused := range g.excused {
		for _, change := range excused {
			if g.changed[line] && !slices.Contains(g.made[line], change) {
				bad = append(bad, fmt.Sprintf("%s:%d: //nomutant:%s excuses nothing: this line has no %s mutant", g.name, line, change, change))
			}
		}
	}
	if len(bad) > 0 {
		slices.Sort(bad)
		return fmt.Errorf("%s", strings.Join(bad, "\n"))
	}
	return nil
}

func (g *generator) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.BinaryExpr:
		g.binary(n)
	case *ast.UnaryExpr:
		if n.Op == token.NOT {
			g.add("not", n.OpPos, edit{n.OpPos, n.X.Pos(), ""}, n)
		}
	case *ast.IfStmt:
		g.condition(n.Cond)
	case *ast.SwitchStmt:
		if n.Tag == nil {
			for _, c := range n.Body.List {
				for _, e := range c.(*ast.CaseClause).List {
					g.condition(e)
				}
			}
		}
	case *ast.IncDecStmt:
		to := map[token.Token]string{token.INC: "--", token.DEC: "++"}[n.Tok]
		g.add("incdec", n.TokPos, edit{n.TokPos, n.TokPos + 2, to}, n)
	case *ast.BlockStmt:
		g.removals(n.List)
	case *ast.CaseClause:
		g.removals(n.Body)
	case *ast.CommClause:
		g.removals(n.Body)
	case *ast.FuncDecl:
		if n.Body != nil {
			g.returns(n.Type, n.Body)
		}
	case *ast.FuncLit:
		g.returns(n.Type, n.Body)
	case *ast.GenDecl:
		if n.Tok == token.CONST {
			g.constants(n)
		}
	}
	return true
}

func (g *generator) binary(n *ast.BinaryExpr) {
	if n.Op == token.ADD && (isString(n.X) || isString(n.Y)) {
		return
	}
	for _, s := range binarySwaps[n.Op] {
		g.add(s.change, n.OpPos, edit{n.OpPos, n.OpPos + token.Pos(len(n.Op.String())), s.to.String()}, n)
	}
	keep := map[token.Token]string{token.LAND: "true", token.LOR: "false"}[n.Op]
	if keep == "" {
		return
	}
	evaluated := map[token.Token]string{token.LAND: " || true)", token.LOR: " && false)"}[n.Op]
	operands := []ast.Expr{n.Y}
	if x, ok := ast.Unparen(n.X).(*ast.BinaryExpr); !ok || x.Op != n.Op {
		operands = append(operands, n.X)
	}
	for _, x := range operands {
		g.replace("operand", x.Pos(), edit{x.Pos(), x.End(), "(" + g.text(x) + evaluated}, n, edit{x.Pos(), x.End(), keep})
	}
}

func isString(e ast.Expr) bool {
	switch e := ast.Unparen(e).(type) {
	case *ast.BasicLit:
		return e.Kind == token.STRING
	case *ast.BinaryExpr:
		return e.Op == token.ADD && (isString(e.X) || isString(e.Y))
	}
	return false
}

func (g *generator) condition(c ast.Expr) {
	switch e := ast.Unparen(c).(type) {
	case *ast.BinaryExpr:
		return
	case *ast.UnaryExpr:
		if e.Op == token.NOT {
			return
		}
	}
	text := g.text(c)
	switch c.(type) {
	case *ast.Ident, *ast.CallExpr, *ast.SelectorExpr, *ast.IndexExpr, *ast.ParenExpr:
		text = "!" + text
	default:
		text = "!(" + text + ")"
	}
	g.add("condition", c.Pos(), edit{c.Pos(), c.End(), text}, c)
}

func (g *generator) removals(list []ast.Stmt) {
	for _, s := range list {
		switch s := s.(type) {
		case *ast.ExprStmt:
			if _, ok := s.X.(*ast.CallExpr); ok {
				g.add("remove", s.Pos(), edit{s.Pos(), s.End(), ""}, s)
			}
		case *ast.AssignStmt:
			if s.Tok == token.DEFINE || !slices.ContainsFunc(s.Lhs, notBlank) {
				continue
			}
			blank := ""
			if s.Tok == token.ASSIGN && !slices.ContainsFunc(s.Rhs, isNil) {
				rhs := g.src[g.tf.Offset(s.Rhs[0].Pos()):g.tf.Offset(s.Rhs[len(s.Rhs)-1].End())]
				blank = strings.Repeat("_, ", len(s.Lhs)-1) + "_ = " + string(rhs)
			}
			g.add("remove", s.Pos(), edit{s.Pos(), s.End(), blank}, s)
		case *ast.BranchStmt:
			if s.Tok == token.CONTINUE || s.Tok == token.BREAK {
				g.add("remove", s.Pos(), edit{s.Pos(), s.End(), ""}, s)
			}
		}
	}
}

func notBlank(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return !ok || id.Name != "_"
}

func isNil(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	return ok && id.Name == "nil"
}

func (g *generator) returns(fn *ast.FuncType, body *ast.BlockStmt) {
	if fn.Results == nil {
		return
	}
	var types []ast.Expr
	for _, f := range fn.Results.List {
		for range max(1, len(f.Names)) {
			types = append(types, f.Type)
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if len(n.Results) == len(types) {
				for i, e := range n.Results {
					g.zeroReturn(n, i, e, g.zero(types[i]))
				}
			}
		}
		return true
	})
}

func (g *generator) zero(t ast.Expr) string {
	switch t := t.(type) {
	case *ast.Ident:
		if z, ok := zeros[t.Name]; ok {
			return z
		}
	case *ast.StarExpr, *ast.MapType, *ast.ChanType, *ast.FuncType, *ast.InterfaceType:
		return "nil"
	case *ast.ArrayType:
		if t.Len == nil {
			return "nil"
		}
	}
	return "*new(" + g.text(t) + ")"
}

func (g *generator) zeroReturn(ret *ast.ReturnStmt, i int, e ast.Expr, zero string) {
	if lit, ok := ast.Unparen(e).(*ast.CompositeLit); g.text(e) == zero || isNil(e) || (ok && len(lit.Elts) == 0) {
		return
	}
	if lit, ok := ast.Unparen(e).(*ast.BasicLit); ok && lit.Kind != token.STRING && constant.Sign(constant.MakeFromLiteral(lit.Value, lit.Kind, 0)) == 0 {
		return
	}
	results := make([]string, len(ret.Results))
	for j, r := range ret.Results {
		results[j] = g.text(r)
	}
	results[i] = zero
	src := "{ _ = " + g.text(e) + "; return " + strings.Join(results, ", ") + " }"
	g.replace("return", e.Pos(), edit{ret.Pos(), ret.End(), src}, ret, edit{e.Pos(), e.End(), zero})
}

func (g *generator) constants(d *ast.GenDecl) {
	for _, spec := range d.Specs {
		for _, v := range spec.(*ast.ValueSpec).Values {
			ast.Inspect(v, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || (lit.Kind != token.INT && lit.Kind != token.FLOAT) {
					return true
				}
				to := "(" + lit.Value + " + 1)"
				if i, err := strconv.ParseInt(lit.Value, 0, 64); err == nil && i < 1<<62 {
					to = strconv.FormatInt(i+1, 10)
				}
				g.add("constant", lit.Pos(), edit{lit.Pos(), lit.End(), to}, lit)
				return true
			})
		}
	}
}

func (g *generator) text(n ast.Node) string {
	return string(g.src[g.tf.Offset(n.Pos()):g.tf.Offset(n.End())])
}

func (g *generator) add(change string, at token.Pos, e edit, shown ast.Node) {
	g.replace(change, at, e, shown, e)
}

func (g *generator) replace(change string, at token.Pos, e edit, shown ast.Node, display edit) {
	line := g.fset.Position(at).Line
	if !g.changed[line] {
		return
	}
	g.made[line] = append(g.made[line], change)
	if slices.Contains(g.excused[line], change) {
		g.skipped++
		return
	}
	s, end := g.tf.Offset(e.start), g.tf.Offset(e.end)
	src := make([]byte, 0, len(g.src)+len(e.text))
	src = append(append(append(src, g.src[:s]...), e.text...), g.src[end:]...)
	ns := g.tf.Offset(shown.Pos())
	from, to := excerpt(g.text(shown), g.tf.Offset(display.start)-ns, g.tf.Offset(display.end)-ns, display.text)
	if change == "remove" && display.text == "" {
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

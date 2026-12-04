package main

import (
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"slices"
	"strings"
	"testing"
)

const sample = `package x

func f(a, b int, ok bool) int {
	if a < b && !ok {
		a++
	}
	g(a)
	a = b
	for {
		continue
	}
	return a + b
}

func g(int) {}
`

const plain = `package x

const limit = 48

type T struct{ n int }

func check(p []int) error { return nil }

func f(ok bool, s string, p []int) (int, error) {
	var err error
	if ok {
		return limit, nil
	}
	switch {
	case ok:
		return 7, nil
	}
	err = check(p)
	if err != nil {
		return 0, err
	}
	v := len(s)
	return v, nil
}

func h() T {
	t := T{n: 1}
	return t
}
`

func lines(from, to int) map[int]bool {
	out := map[int]bool{}
	for i := from; i <= to; i++ {
		out[i] = true
	}
	return out
}

func names(t *testing.T, src string, changed map[int]bool) []string {
	t.Helper()
	ms, excused, err := mutants("x.go", []byte(src), changed)
	if err != nil || excused != 0 {
		t.Fatalf("mutants: %v, %d excused", err, excused)
	}
	var got []string
	for _, m := range ms {
		got = append(got, m.String())
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "x.go", m.src, 0)
		if err != nil {
			t.Errorf("%s: the mutated file does not parse: %v", m, err)
			continue
		}
		if _, err := (&types.Config{}).Check("x", fset, []*ast.File{f}, nil); err != nil {
			t.Errorf("%s: the mutated file does not build: %v", m, err)
		}
	}
	slices.Sort(got)
	return got
}

func TestMutantsOnChangedLines(t *testing.T) {
	got := names(t, sample, lines(4, 12))
	want := []string{
		"x.go:4:7: boundary: `a < b` became `a <= b`",
		"x.go:4:7: negation: `a < b` became `a >= b`",
		"x.go:4:11: logical: `a < b && !ok` became `a < b || !ok`",
		"x.go:4:5: operand: `a < b && !ok` became `true && !ok`",
		"x.go:4:14: operand: `a < b && !ok` became `a < b && true`",
		"x.go:4:14: not: `!ok` became `ok`",
		"x.go:5:4: incdec: `a++` became `a--`",
		"x.go:7:2: remove: removed `g(a)`",
		"x.go:8:2: remove: `a = b` became `_ = b`",
		"x.go:10:3: remove: removed `continue`",
		"x.go:12:9: return: `return a + b` became `return 0`",
		"x.go:12:11: arithmetic: `a + b` became `a - b`",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("mutants:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestPlainConditionsReturnsAndConstantsGetMutants(t *testing.T) {
	got := names(t, plain, lines(1, 29))
	want := []string{
		"x.go:3:15: constant: `48` became `49`",
		"x.go:11:5: condition: `ok` became `!ok`",
		"x.go:12:10: return: `return limit, nil` became `return 0, nil`",
		"x.go:15:7: condition: `ok` became `!ok`",
		"x.go:16:10: return: `return 7, nil` became `return 0, nil`",
		"x.go:18:2: remove: `err = check(p)` became `_ = check(p)`",
		"x.go:19:9: negation: `err != nil` became `err == nil`",
		"x.go:20:13: return: `return 0, err` became `return 0, nil`",
		"x.go:23:9: return: `return v, nil` became `return 0, nil`",
		"x.go:28:9: return: `return t` became `return *new(T)`",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("mutants:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

const tricky = `package x

type T struct{ n int }

var errX error

func name(s string) string {
	return "a-" + s + "-" + s
}

func pick(m map[string]int, k string) bool {
	v, ok := m[k]
	if !ok || v > 1 {
		return true
	}
	return false
}

func empty() (T, error) {
	return T{}, errX
}
`

const edges = `package x

const (
	huge  = 9223372036854775807
	edge  = 4611686018427387904
	ratio = 0.5
	label = "n"
)

var sink []int

func g(ch chan int, n int) (*int, []int, [2]int, func() int) {
	var arr [2]int //nomutant:boundary unchanged line
	switch n {
	case 1:
		sink = nil
		_ = append(sink, n)
		arr[0] = n
		n += 2
		sink = append(sink, n)
	}
	select {
	case v := <-ch:
		sink = append(sink, v)
	default:
	}
	for range n {
		break
	}
	f := func() int { return n }
	return &n, sink, arr, f
}

type T struct{ n int }

func h(s, t string) bool { return "a"+s+t == s+"-"+t }

func k(a, b, c int) int { return a + b + c }

func w(done chan bool) bool {
	if <-done {
		return true
	}
	return false
}

func lit() T { return T{n: 1} }

func lbl() string { return "x" }
`

func TestEdgeCasesGetTheRightMutants(t *testing.T) {
	changed := lines(1, 49)
	delete(changed, 13)
	got := names(t, edges, changed)
	want := []string{
		"x.go:4:10: constant: `9223372036854775807` became `(9223372036854775807 + 1)`",
		"x.go:5:10: constant: `4611686018427387904` became `(4611686018427387904 + 1)`",
		"x.go:6:10: constant: `0.5` became `(0.5 + 1)`",
		"x.go:16:3: remove: removed `sink = nil`",
		"x.go:18:3: remove: `arr[0] = n` became `_ = n`",
		"x.go:19:3: remove: removed `n += 2`",
		"x.go:20:3: remove: `sink = append(sink, n)` became `_ = append(sink, n)`",
		"x.go:24:3: remove: `sink = append(sink, v)` became `_ = append(sink, v)`",
		"x.go:28:3: remove: removed `break`",
		"x.go:30:27: return: `return n` became `return 0`",
		"x.go:31:9: return: `return &n, sink, arr, f` became `return nil, sink, arr, f`",
		"x.go:31:13: return: `return &n, sink, arr, f` became `return &n, nil, arr, f`",
		"x.go:31:19: return: `return &n, sink, arr, f` became `return &n, sink, *new([2]int), f`",
		"x.go:31:24: return: `return &n, sink, arr, f` became `return &n, sink, arr, nil`",
		"x.go:36:35: return: `return \"a\"+s+t == s+\"-\"+t` became `return false`",
		"x.go:36:43: negation: `\"a\"+s+t == s+\"-\"+t` became `\"a\"+s+t != s+\"-\"+t`",
		"x.go:38:34: return: `return a + b + c` became `return 0`",
		"x.go:38:36: arithmetic: `a + b` became `a - b`",
		"x.go:38:40: arithmetic: `a + b + c` became `a + b - c`",
		"x.go:41:5: condition: `<-done` became `!(<-done)`",
		"x.go:42:10: return: `return true` became `return false`",
		"x.go:47:23: return: `return T{n: 1}` became `return *new(T)`",
		"x.go:49:28: return: `return \"x\"` became `return \"\"`",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("mutants:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	ms, _, err := mutants("x.go", []byte(edges), changed)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.line == 31 && m.col == 13 && !strings.Contains(string(m.src), "{ _ = sink; return &n, nil, arr, f }") {
			t.Errorf("%s: the mutated file does not return nil:\n%s", m, m.src)
		}
	}
}

func TestMutantsBuildAndDiffer(t *testing.T) {
	got := names(t, tricky, lines(1, 21))
	want := []string{
		"x.go:8:9: return: `return \"a-\" + s + \"-\" + s` became `return \"\"`",
		"x.go:13:5: operand: `!ok || v > 1` became `false || v > 1`",
		"x.go:13:5: not: `!ok` became `ok`",
		"x.go:13:9: logical: `!ok || v > 1` became `!ok && v > 1`",
		"x.go:13:12: operand: `!ok || v > 1` became `!ok || false`",
		"x.go:13:14: boundary: `v > 1` became `v >= 1`",
		"x.go:13:14: negation: `v > 1` became `v <= 1`",
		"x.go:14:10: return: `return true` became `return false`",
		"x.go:20:14: return: `return T{}, errX` became `return T{}, nil`",
	}
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("mutants:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestMutantsOnlyOnChangedLines(t *testing.T) {
	ms, _, err := mutants("x.go", []byte(sample), lines(12, 12))
	if err != nil {
		t.Fatal(err)
	}
	if len(ms) != 2 || ms[0].line != 12 || ms[1].line != 12 {
		t.Errorf("want only the 2 mutants on line 12, got %v", ms)
	}
}

func TestMutantsLeaveStringsAndGeneratedFilesAlone(t *testing.T) {
	ms, _, err := mutants("x.go", []byte("package x\n\nfunc f(s string) string { return \"a\" + s }\n"), lines(1, 5))
	if err != nil || slices.ContainsFunc(ms, func(m mutant) bool { return m.change == "arithmetic" }) {
		t.Errorf("a string sum: want no arithmetic mutant, got %v, %v", ms, err)
	}
	ms, _, err = mutants("x.go", []byte("// Code generated by hand. DO NOT EDIT.\n\npackage x\n\nfunc f(a int) bool { return a < 1 }\n"), lines(1, 5))
	if !errors.Is(err, errGenerated) || len(ms) != 0 {
		t.Errorf("generated file: want no mutants and errGenerated, got %v, %v", ms, err)
	}
}

func TestExceptionExcusesOnlyItsChangeOnItsLine(t *testing.T) {
	src := "package x\n\nfunc f(a int) bool {\n\treturn a < 1 //nomutant:boundary a is never 1 here\n}\n"
	ms, excused, err := mutants("x.go", []byte(src), lines(1, 5))
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	for _, m := range ms {
		kept = append(kept, m.change)
	}
	slices.Sort(kept)
	if excused != 1 || !slices.Equal(kept, []string{"negation", "return"}) {
		t.Errorf("want boundary excused and negation and return kept, got %d excused and %v", excused, ms)
	}
}

func TestExceptionNeedsAReasonAtTheEndOfTheLine(t *testing.T) {
	for name, c := range map[string]struct{ line, want string }{
		"no reason":        {"\treturn a < 1 //nomutant:boundary\n", exceptionHelp},
		"a dot":            {"\treturn a < 1 //nomutant:boundary .\n", exceptionHelp},
		"one word":         {"\treturn a < 1 //nomutant:boundary fine\n", exceptionHelp},
		"a word and a dot": {"\treturn a < 1 //nomutant:boundary fine .\n", exceptionHelp},
		"a space":          {"\treturn a < 1 // nomutant:boundary a is never 1\n", exceptionHelp},
		"an unknown name":  {"\treturn a < 1 //nomutant:bounds a is never 1\n", `no change is called "bounds"`},
		"its own line":     {"\t//nomutant:boundary a is never 1\n\treturn a < 1\n", exceptionHelp},
		"all changes":      {"\treturn a < 1 //nomutant:all a is never 1\n", `no change is called "all"`},
		"excuses nothing":  {"\treturn a < 1 //nomutant:arithmetic no sum on this line\n", "excuses nothing"},
	} {
		src := "package x\n\nfunc f(a int) bool {\n" + c.line + "}\n"
		if _, _, err := mutants("x.go", []byte(src), lines(1, 6)); err == nil || !strings.Contains(err.Error(), "x.go:4: ") || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: want an error naming x.go:4 with %q, got %v", name, c.want, err)
		}
	}
}

func TestLongExpressionsShowTheChangedPart(t *testing.T) {
	from, to := excerpt(strings.Repeat("a", 60)+" < "+strings.Repeat("b", 60), 61, 62, "<=")
	if !strings.HasPrefix(from, "...") || !strings.HasSuffix(from, "...") || !strings.Contains(from, " < ") || !strings.Contains(to, " <= ") {
		t.Errorf("excerpt: %q became %q", from, to)
	}
}

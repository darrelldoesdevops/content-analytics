package lint

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

const refusalTest = "TestRefusesUndocumented"

type testEvent struct {
	Action, Package, Test string
}

func unrefused(events []testEvent, pkgs []string) []string {
	if len(pkgs) == 0 {
		return []string{"the fakes layer in internal/lint/layers_test.go is empty, so no fake is checked"}
	}
	var out []string
	for _, p := range pkgs {
		if !slices.ContainsFunc(events, func(e testEvent) bool {
			name, ok := strings.CutPrefix(e.Test, refusalTest+"/")
			return ok && e.Action == "pass" && e.Package == module+p && strings.HasPrefix(name, "an_undocumented_")
		}) {
			out = append(out, fmt.Sprintf(`%s has no passing %s case named "an undocumented ..." that sends a parameter or metric its platform does not document and expects the refusal; add one like internal/fake/instagramapi/instagramapi_test.go`, p, refusalTest))
		}
	}
	return out
}

func unasserted(files []goFile, pkgs []string) []string {
	var out []string
	for _, f := range files {
		if !slices.Contains(pkgs, f.pkg) || !strings.HasSuffix(f.rel, "_test.go") {
			continue
		}
		for _, d := range f.file.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Recv != nil || fn.Name.Name != refusalTest {
				continue
			}
			runs := 0
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) != 2 {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); !ok || sel.Sel.Name != "Run" {
					return true
				}
				runs++
				if lit, ok := call.Args[1].(*ast.FuncLit); !ok || !asserts(lit) {
					out = append(out, fmt.Sprintf("%s: this %s subtest never calls Error, Errorf, Fatal or Fatalf on its own t, so it passes whatever the fake answers", f.fset.Position(call.Pos()), refusalTest))
				}
				return true
			})
			if runs == 0 {
				out = append(out, fmt.Sprintf("%s: %s runs no subtests; run each case with t.Run", f.fset.Position(fn.Pos()), refusalTest))
			}
		}
	}
	return out
}

func asserts(lit *ast.FuncLit) bool {
	params := lit.Type.Params.List
	if len(params) != 1 || len(params[0].Names) != 1 {
		return false
	}
	t := params[0].Names[0].Name
	found := false
	ast.Inspect(lit.Body, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return !found
		}
		x, ok := sel.X.(*ast.Ident)
		found = found || (ok && x.Name == t && slices.Contains([]string{"Error", "Errorf", "Fatal", "Fatalf"}, sel.Sel.Name))
		return !found
	})
	return found
}

func TestFakesRefuseUndocumented(t *testing.T) {
	args := []string{"test", "-json", "-run", "^" + refusalTest + "$"}
	for _, p := range fakes {
		args = append(args, "./"+p)
	}
	cmd := testexec.Command(t, "go", args...)
	cmd.Dir = filepath.Join("..", "..")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, runErr := cmd.Output()
	var events []testEvent
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var e testEvent
		if err := dec.Decode(&e); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
		}
		events = append(events, e)
	}
	if runErr != nil && len(events) == 0 {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), runErr, stderr.String())
	}
	for _, msg := range slices.Concat(unrefused(events, fakes), unasserted(moduleFiles(t).files, fakes)) {
		t.Error(msg)
	}

	pass := func(pkg, name string) testEvent {
		return testEvent{"pass", module + pkg, refusalTest + "/" + name}
	}
	for _, c := range []struct {
		name   string
		events []testEvent
		pkgs   []string
		want   int
	}{
		{"a fake refusing an undocumented metric", []testEvent{pass("internal/fake", "an_undocumented_metric")}, []string{"internal/fake"}, 0},
		{"a fake with only documented cases", []testEvent{pass("internal/fake", "a_documented_request")}, []string{"internal/fake"}, 1},
		{"a fake whose undocumented case fails", []testEvent{{"fail", module + "internal/fake", refusalTest + "/an_undocumented_parameter"}}, []string{"internal/fake"}, 1},
		{"the case in another test", []testEvent{{"pass", module + "internal/fake", "TestOther/an_undocumented_parameter"}}, []string{"internal/fake"}, 1},
		{"the case in another fake", []testEvent{pass("internal/fakeyoutube", "an_undocumented_metric")}, []string{"internal/fake"}, 1},
		{"a fake with no test at all", nil, []string{"internal/fake"}, 1},
		{"an empty fakes layer", []testEvent{pass("internal/fake", "an_undocumented_metric")}, nil, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := unrefused(c.events, c.pkgs); len(got) != c.want {
				t.Errorf("got %q, want %d messages", got, c.want)
			}
		})
	}

	for _, c := range []struct {
		name, src string
		want      int
	}{
		{"a case that asserts", `func TestRefusesUndocumented(t *testing.T) { t.Run("an undocumented metric", func(t *testing.T) { if bad { t.Errorf("x") } }) }`, 0},
		{"a case that fails fast", `func TestRefusesUndocumented(t *testing.T) { t.Run("an undocumented metric", func(st *testing.T) { st.Fatal("x") }) }`, 0},
		{"a case with no assertion", `func TestRefusesUndocumented(t *testing.T) { t.Run("an undocumented metric", func(t *testing.T) { _ = get() }) }`, 1},
		{"a case asserting on the outer t", `func TestRefusesUndocumented(t *testing.T) { t.Run("an undocumented metric", func(st *testing.T) { t.Error("x") }) }`, 1},
		{"a case run through a named function", `func TestRefusesUndocumented(t *testing.T) { t.Run("an undocumented metric", check) }`, 1},
		{"no subtests", `func TestRefusesUndocumented(t *testing.T) { t.Error("x") }`, 1},
		{"another test", `func TestOther(t *testing.T) { t.Run("an undocumented metric", func(t *testing.T) {}) }`, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, "x_test.go", "package fake\n"+c.src, 0)
			if err != nil {
				t.Fatal(err)
			}
			if got := unasserted([]goFile{{rel: "internal/fake/x_test.go", pkg: "internal/fake", fset: fset, file: f}}, []string{"internal/fake"}); len(got) != c.want {
				t.Errorf("got %q, want %d messages", got, c.want)
			}
		})
	}
}

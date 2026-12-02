package lint

import (
	"go/ast"
	"testing"
)

const refusedByAllowed = "internal/page/home.go checkoutPace"

func TestRefusedOnlyForCheckoutDays(t *testing.T) {
	t.Run("the module calls it once", func(t *testing.T) {
		var uses []refusedUse
		for _, f := range moduleFiles(t).files {
			if f.pkg != contentPkg {
				uses = append(uses, refusedByUses(f)...)
			}
		}
		for _, u := range uses {
			if u.where != refusedByAllowed {
				t.Errorf("%s: content.RefusedBy carries Vercel's own words for a refused checkout day, only in %s; use a fixed content.Missing... reason", u.at, refusedByAllowed)
			}
		}
		if len(uses) != 1 {
			t.Errorf("content.RefusedBy is used %d times (%v); want once, in %s", len(uses), uses, refusedByAllowed)
		}
	})

	for _, c := range []struct {
		name, path, src string
		where           string
	}{
		{"the checkout pace", "internal/page/home.go", `package page
import CONTENT
func checkoutPace(words string) content.MissingReason { return content.RefusedBy(words) }`, refusedByAllowed},
		{"another page function", "internal/page/home.go", `package page
import CONTENT
func pieceRow(words string) content.MissingReason { return content.RefusedBy(words) }`, "internal/page/home.go pieceRow"},
		{"a collector", "internal/checkout/checkout.go", `package checkout
import CONTENT
func refused(words string) content.MissingReason { return content.RefusedBy(words) }`, "internal/checkout/checkout.go refused"},
		{"a renamed import", "internal/checkout/checkout.go", `package checkout
import c CONTENT
func refused(words string) c.MissingReason { return c.RefusedBy(words) }`, "internal/checkout/checkout.go refused"},
		{"a function value", "internal/checkout/checkout.go", `package checkout
import CONTENT
var refused = content.RefusedBy`, "internal/checkout/checkout.go"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := snippet(t, c.path, c.src)
			if got := refusedByUses(f); len(got) != 1 || got[0].where != c.where {
				t.Fatalf("got %v, want one use in %s", got, c.where)
			}
		})
	}
}

type refusedUse struct{ at, where string }

func refusedByUses(f goFile) []refusedUse {
	var uses []refusedUse
	for _, decl := range f.file.Decls {
		where := f.rel
		if fn, ok := decl.(*ast.FuncDecl); ok {
			where += " " + fn.Name.Name
		}
		ast.Inspect(decl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && isObject(f.info.Uses[id], contentPkg, "RefusedBy") {
				uses = append(uses, refusedUse{f.fset.Position(id.Pos()).String(), where})
			}
			return true
		})
	}
	return uses
}

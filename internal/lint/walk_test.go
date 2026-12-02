package lint

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

const contentPkg = "internal/content"

type goFile struct {
	rel, pkg string
	fset     *token.FileSet
	file     *ast.File
	info     *types.Info
}

type loaded struct {
	fset    *token.FileSet
	files   []goFile
	exports map[string]string
}

var (
	loadMu sync.Mutex
	walked *loaded
)

func moduleFiles(t *testing.T) *loaded {
	t.Helper()
	loadMu.Lock()
	defer loadMu.Unlock()
	if walked == nil {
		walked = loadModule(t)
	}
	return walked
}

func loadModule(t *testing.T) *loaded {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	l := &loaded{fset: token.NewFileSet()}
	seen := map[string]bool{}
	for _, tags := range [][]string{nil, {"-tags", "verify"}} {
		pkgs := goList(t, append([]string{"-test", "-export", "-deps"}, tags...)...)
		exports := map[string]string{}
		inPackageTests := map[string]bool{}
		for _, p := range pkgs {
			exports[p.ImportPath] = p.Export
			if base := basePath(p.ImportPath); p.ForTest != "" && module+base == p.ForTest {
				inPackageTests[base] = true
			}
		}
		if l.exports == nil {
			l.exports = exports
		}
		for _, p := range pkgs {
			base := basePath(p.ImportPath)
			own := p.Module != nil && p.Module.Path+"/" == module && !strings.HasSuffix(base, ".test")
			if !own || (p.ForTest == "" && inPackageTests[base]) || (p.ForTest != "" && module+strings.TrimSuffix(base, "_test") != p.ForTest) {
				continue
			}
			if len(p.CgoFiles) > 0 {
				t.Fatalf("%s has cgo files, which the lint walker cannot type-check", base)
			}
			files := make([]*ast.File, len(p.GoFiles))
			for i, name := range p.GoFiles {
				if files[i], err = parser.ParseFile(l.fset, filepath.Join(p.Dir, name), nil, parser.ParseComments); err != nil {
					t.Fatal(err)
				}
			}
			info := typeCheck(t, l.fset, module+p.ImportPath, files, exports, p.ImportMap)
			for _, f := range files {
				abs := l.fset.Position(f.Package).Filename
				rel, err := filepath.Rel(root, abs)
				if err != nil {
					t.Fatal(err)
				}
				if !seen[abs] {
					seen[abs] = true
					l.files = append(l.files, goFile{filepath.ToSlash(rel), strings.TrimSuffix(base, "_test"), l.fset, f, info})
				}
			}
		}
	}
	if len(l.files) < 20 {
		t.Fatalf("type-checked only %d Go files; the walk is not reaching the module", len(l.files))
	}
	return l
}

func basePath(importPath string) string {
	base, _, _ := strings.Cut(importPath, " ")
	return base
}

type importerFunc func(string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

func typeCheck(t *testing.T, fset *token.FileSet, pkgPath string, files []*ast.File, exports, importMap map[string]string) *types.Info {
	t.Helper()
	gc := importer.ForCompiler(fset, "gc", func(path string) (io.ReadCloser, error) {
		if file := exports[strings.TrimPrefix(path, module)]; file != "" {
			return os.Open(file)
		}
		return nil, fmt.Errorf("go list gave no export data for %s", path)
	})
	info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}}
	var errs []string
	conf := types.Config{
		Importer: importerFunc(func(path string) (*types.Package, error) {
			if mapped, ok := importMap[path]; ok {
				path = mapped
			}
			return gc.Import(path)
		}),
		Error: func(err error) { errs = append(errs, err.Error()) },
	}
	_, _ = conf.Check(pkgPath, fset, files, info)
	if len(errs) > 0 {
		t.Fatalf("type-checking %s: %s", pkgPath, strings.Join(errs, "\n"))
	}
	return info
}

func snippet(t *testing.T, rel, src string) goFile {
	t.Helper()
	l := moduleFiles(t)
	fset := token.NewFileSet()
	src = strings.ReplaceAll(src, "CONTENT", strconv.Quote(module+contentPkg))
	f, err := parser.ParseFile(fset, rel, src, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	pkg := path.Dir(rel)
	return goFile{rel, pkg, fset, f, typeCheck(t, fset, module+pkg, []*ast.File{f}, l.exports, nil)}
}

func isObject(obj types.Object, pkg, name string) bool {
	return obj != nil && obj.Pkg() != nil && strings.TrimPrefix(basePath(obj.Pkg().Path()), module) == pkg && obj.Name() == name
}

func isNamed(t types.Type, pkg, name string) bool {
	if ptr, ok := types.Unalias(t).(*types.Pointer); ok {
		t = ptr.Elem()
	}
	named, ok := types.Unalias(t).(*types.Named)
	return ok && isObject(named.Obj(), pkg, name)
}

func callee(info *types.Info, fun ast.Expr) types.Object {
	switch fun := ast.Unparen(fun).(type) {
	case *ast.Ident:
		return info.Uses[fun]
	case *ast.SelectorExpr:
		return info.Uses[fun.Sel]
	}
	return nil
}

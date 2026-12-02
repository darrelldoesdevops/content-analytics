package lint

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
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
	fset            *token.FileSet
	files           []goFile
	exports         map[string]string
	nestedModules   []string
	outsideTheBuild int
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
		root, err := filepath.Abs(filepath.Join("..", ".."))
		if err != nil {
			t.Fatal(err)
		}
		l := loadModule(t, root)
		if len(l.files) < 20 {
			t.Fatalf("read only %d Go files; the walk is not reaching the module", len(l.files))
		}
		walked = l
	}
	return walked
}

func loadModule(t *testing.T, root string) *loaded {
	t.Helper()
	l := &loaded{fset: token.NewFileSet()}
	parsed := map[string]*ast.File{}
	parse := func(abs string) *ast.File {
		if f, ok := parsed[abs]; ok {
			return f
		}
		f, err := parser.ParseFile(l.fset, abs, nil, parser.ParseComments)
		if err != nil {
			t.Fatal(err)
		}
		parsed[abs] = f
		return f
	}
	byPath := map[string]goFile{}
	add := func(abs string, f *ast.File, info *types.Info) {
		if _, ok := byPath[abs]; ok {
			return
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			t.Fatal(err)
		}
		rel = filepath.ToSlash(rel)
		byPath[abs] = goFile{rel, path.Dir(rel), l.fset, f, info}
	}
	inBuild := map[string][]*ast.File{}
	for _, tags := range [][]string{nil, {"-tags", "verify"}} {
		pkgs := goList(t, root, append([]string{"-test", "-export", "-deps"}, tags...)...)
		exports := map[string]string{}
		inPackageTests := map[string]bool{}
		for _, p := range pkgs {
			exports[p.ImportPath] = p.Export
			if base := basePath(p.ImportPath); p.ForTest != "" && module+base == p.ForTest {
				inPackageTests[base] = true
			}
		}
		first := l.exports == nil
		if first {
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
				files[i] = parse(filepath.Join(p.Dir, name))
			}
			info := typeCheck(t, l.fset, module+p.ImportPath, files, exports, p.ImportMap, true)
			for _, f := range files {
				abs := l.fset.Position(f.Package).Filename
				add(abs, f, info)
				if key := filepath.Dir(abs) + " " + f.Name.Name; first && !slices.Contains(inBuild[key], f) {
					inBuild[key] = append(inBuild[key], f)
				}
			}
		}
	}
	outside := map[string][]*ast.File{}
	var keys []string
	err := filepath.WalkDir(root, func(abs string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := d.Name()
		switch {
		case d.IsDir():
			if abs != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata" || abs == filepath.Join(root, "data")) {
				return filepath.SkipDir
			}
		case name == "go.mod" && filepath.Dir(abs) != root:
			rel, _ := filepath.Rel(root, abs)
			l.nestedModules = append(l.nestedModules, filepath.ToSlash(rel))
		case strings.HasSuffix(name, ".go"):
			if _, ok := byPath[abs]; !ok {
				f := parse(abs)
				key := filepath.Dir(abs) + " " + f.Name.Name
				if outside[key] == nil {
					keys = append(keys, key)
				}
				outside[key] = append(outside[key], f)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		dir, _, _ := strings.Cut(key, " ")
		rel, _ := filepath.Rel(root, dir)
		info := typeCheck(t, l.fset, module+filepath.ToSlash(rel), slices.Concat(inBuild[key], outside[key]), l.exports, nil, false)
		for _, f := range outside[key] {
			add(l.fset.Position(f.Package).Filename, f, info)
			l.outsideTheBuild++
		}
	}
	for _, abs := range slices.Sorted(maps.Keys(byPath)) {
		l.files = append(l.files, byPath[abs])
	}
	return l
}

func basePath(importPath string) string {
	base, _, _ := strings.Cut(importPath, " ")
	return base
}

type importerFunc func(string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

func typeCheck(t *testing.T, fset *token.FileSet, pkgPath string, files []*ast.File, exports, importMap map[string]string, strict bool) *types.Info {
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
	if strict && len(errs) > 0 {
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
	return goFile{rel, pkg, fset, f, typeCheck(t, fset, module+pkg, []*ast.File{f}, l.exports, nil, true)}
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

func TestOneModule(t *testing.T) {
	if nested := moduleFiles(t).nestedModules; len(nested) > 0 {
		t.Errorf("nested Go modules %v: go test ./... skips their code; keep all Go code in the one module", nested)
	}
}

func TestWalkerReadsEveryFile(t *testing.T) {
	root := t.TempDir()
	write := func(rel, src string) {
		abs := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(strings.ReplaceAll(src, "CONTENT", strconv.Quote(module+contentPkg))), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gomod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(string(gomod), "\ngo ")
	goVersion, _, _ := strings.Cut(after, "\n")
	write("go.mod", "module "+strings.TrimSuffix(module, "/")+"\n\ngo "+goVersion+"\n")
	sources, err := filepath.Glob(filepath.Join("..", "content", "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range sources {
		if !strings.HasSuffix(src, "_test.go") {
			b, err := os.ReadFile(src)
			if err != nil {
				t.Fatal(err)
			}
			write(filepath.Join(contentPkg, filepath.Base(src)), string(b))
		}
	}
	write("internal/page/page.go", "package page\n")
	cases := map[string]string{
		"internal/page/zz_linux.go":       "package page\n\nimport CONTENT\n\ntype wrapped struct{ content.CheckIn }\n",
		"internal/page/zz_windows.go":     "package page\n\nimport CONTENT\n\ntype wrappedToo struct{ *content.CheckIn }\n",
		"internal/page/zz_integration.go": "//go:build integration\n\npackage page\n\nimport (\n\t\"time\"\n\n\tCONTENT\n)\n\nfunc due(c content.CheckIn) content.Span { return c.SpanDue(time.Time{}) }\n",
		"internal/page/zz_ignore.go":      "//go:build ignore\n\npackage main\n\nimport (\n\t\"time\"\n\n\tc CONTENT\n)\n\nfunc main() { _ = c.CountedSince(time.Time{}) }\n",
	}
	for rel, src := range cases {
		write(rel, src)
	}
	write("tools/nested/go.mod", "module example.com/nested\n")
	write("tools/nested/n.go", "package nested\n\n// x is y.\nvar x = 1\n")

	l := loadModule(t, root)
	if !slices.Equal(l.nestedModules, []string{"tools/nested/go.mod"}) {
		t.Errorf("nested modules %v, want tools/nested/go.mod", l.nestedModules)
	}
	seen := map[string]bool{}
	for _, f := range l.files {
		seen[f.rel] = true
		if _, ok := cases[f.rel]; ok {
			if got := checkInCopies(f); len(got) != 1 {
				t.Errorf("%s: got %d Check-in copies, want 1: %q", f.rel, len(got), got)
			}
		}
		if f.rel == "tools/nested/n.go" && len(strayComments(f.fset, f.file)) != 1 {
			t.Error("tools/nested/n.go: its stray comment was not found")
		}
	}
	for _, rel := range append(slices.Sorted(maps.Keys(cases)), "tools/nested/n.go") {
		if !seen[rel] {
			t.Errorf("the walker never read %s", rel)
		}
	}
}

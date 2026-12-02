package lint

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

const module = "github.com/darrelldoesdevops/content-analytics/"

type layer struct {
	pkgs, may []string
}

var (
	collectors = []string{"internal/youtube", "internal/instagram", "internal/checkout"}
	product    = append([]string{"internal/content", "internal/atomicfile", "internal/datarepo", "internal/runs", "internal/raw", "internal/store", "internal/pass", "internal/page", "internal/secretfile"}, collectors...)
	fakes      = []string{"internal/fakeyoutube", "internal/fake/instagramapi", "internal/fake"}
	testOnly   = append(slices.Clone(fakes), "internal/verify", "internal/testexec")
)

var layers = []layer{
	{[]string{"internal/content", "internal/atomicfile", "internal/datarepo", "internal/secretfile"}, nil},
	{[]string{"internal/runs"}, []string{"internal/content"}},
	{[]string{"internal/raw"}, []string{"internal/content", "internal/runs", "internal/atomicfile"}},
	{[]string{"internal/store"}, []string{"internal/content", "internal/raw", "internal/runs", "internal/atomicfile"}},
	{[]string{"internal/pass"}, []string{"internal/content", "internal/raw", "internal/runs", "internal/store", "internal/atomicfile"}},
	{collectors, []string{"internal/content", "internal/raw", "internal/pass", "internal/store", "internal/secretfile"}},
	{[]string{"internal/page"}, []string{"internal/content", "internal/store"}},
	{[]string{"cmd/ca"}, product},
	{[]string{"internal/fakeyoutube", "internal/fake/instagramapi"}, nil},
	{[]string{"internal/fake"}, []string{"internal/content", "internal/raw", "internal/pass"}},
	{[]string{"internal/verify"}, append(slices.Clone(product), fakes...)},
	{[]string{"internal/jev"}, []string{"internal/secretfile"}},
	{[]string{"tools/..."}, []string{"internal/jev"}},
	{[]string{"internal/lint"}, nil},
	{[]string{"internal/testexec"}, nil},
}

var verifyLayers = []layer{
	{[]string{"cmd/ca"}, append(append(slices.Clone(product), "internal/verify"), fakes...)},
}

type pkg struct {
	ImportPath, Dir                                                                  string
	Imports, TestImports, XTestImports, GoFiles, TestGoFiles, XTestGoFiles, CgoFiles []string
}

func goList(t *testing.T, tags ...string) []pkg {
	t.Helper()
	args := append([]string{"list", "-e", "-json=ImportPath,Dir,Imports,TestImports,XTestImports,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles"}, tags...)
	cmd := testexec.Command(t, "go", append(args, "./...")...)
	cmd.Dir = filepath.Join("..", "..")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	var pkgs []pkg
	dec := json.NewDecoder(bytes.NewReader(out))
	for {
		var p pkg
		if err := dec.Decode(&p); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		p.ImportPath = strings.TrimPrefix(p.ImportPath, module)
		pkgs = append(pkgs, p)
	}
	if len(pkgs) < 10 {
		t.Fatalf("go list found only %d packages; it is not reaching the module", len(pkgs))
	}
	return pkgs
}

func matches(pattern, pkg string) bool {
	if prefix, ok := strings.CutSuffix(pattern, "/..."); ok {
		return pkg == prefix || strings.HasPrefix(pkg, prefix+"/")
	}
	return pattern == pkg
}

func layerOf(table []layer, pkg string) int {
	return slices.IndexFunc(table, func(l layer) bool {
		return slices.ContainsFunc(l.pkgs, func(p string) bool { return matches(p, pkg) })
	})
}

func testTable(table []layer) []layer {
	out := make([]layer, len(table))
	for i, l := range table {
		may := slices.Clone(testOnly)
		for next := slices.Clone(l.may); len(next) > 0; {
			p := next[0]
			next = next[1:]
			if slices.Contains(may, p) {
				continue
			}
			may = append(may, p)
			if j := layerOf(table, p); j >= 0 {
				next = append(next, table[j].may...)
			}
		}
		out[i] = layer{l.pkgs, may}
	}
	return out
}

func forbidden(graph map[string][]string, table []layer, tests bool) []string {
	var out []string
	for _, from := range slices.Sorted(maps.Keys(graph)) {
		i := layerOf(table, from)
		if i < 0 {
			if !tests {
				out = append(out, fmt.Sprintf("%s is in no layer; add it to the table in internal/lint/layers_test.go", from))
			}
			continue
		}
		who := from
		if tests {
			who = "tests of " + from
		}
		for _, to := range graph[from] {
			if !strings.HasPrefix(to, module) {
				continue
			}
			to = strings.TrimPrefix(to, module)
			if tests && to == from {
				continue
			}
			if strings.HasPrefix(to, "cmd/") || !slices.ContainsFunc(table[i].may, func(p string) bool { return matches(p, to) }) {
				out = append(out, fmt.Sprintf("%s may not import %s", who, to))
			}
		}
	}
	return out
}

func TestLayers(t *testing.T) {
	for _, build := range []struct {
		name  string
		tags  []string
		table []layer
	}{
		{"default build", nil, layers},
		{"verify build", []string{"-tags", "verify"}, append(slices.Clone(verifyLayers), layers...)},
	} {
		t.Run(build.name, func(t *testing.T) {
			graph, tests := map[string][]string{}, map[string][]string{}
			for _, p := range goList(t, build.tags...) {
				graph[p.ImportPath] = p.Imports
				tests[p.ImportPath] = slices.Concat(p.TestImports, p.XTestImports)
			}
			for _, edge := range slices.Concat(forbidden(graph, build.table, false), forbidden(tests, testTable(build.table), true)) {
				t.Error(edge)
			}
		})
	}

	for _, c := range []struct {
		name  string
		graph map[string][]string
		tests bool
		want  []string
	}{
		{"a listed edge", map[string][]string{"internal/raw": {module + "internal/runs", "fmt"}}, false, nil},
		{"a platform fake reading product constants", map[string][]string{"internal/fake/instagramapi": {module + "internal/instagram"}}, false, []string{"internal/fake/instagramapi may not import internal/instagram"}},
		{"one collector importing another", map[string][]string{"internal/youtube": {module + "internal/checkout"}}, false, []string{"internal/youtube may not import internal/checkout"}},
		{"the product importing a fake", map[string][]string{"cmd/ca": {module + "internal/fake"}}, false, []string{"cmd/ca may not import internal/fake"}},
		{"tooling importing the product", map[string][]string{"tools/jev": {module + "internal/store"}}, false, []string{"tools/jev may not import internal/store"}},
		{"anything importing cmd", map[string][]string{"internal/verify": {module + "cmd/ca"}}, false, []string{"internal/verify may not import cmd/ca"}},
		{"a collector's test using a fake and a lower layer", map[string][]string{"internal/youtube": {module + "internal/fakeyoutube", module + "internal/runs", module + "internal/testexec", module + "internal/youtube"}}, true, nil},
		{"a collector's test importing another collector", map[string][]string{"internal/youtube": {module + "internal/checkout"}}, true, []string{"tests of internal/youtube may not import internal/checkout"}},
		{"a test importing tooling", map[string][]string{"internal/store": {module + "tools/jev"}}, true, []string{"tests of internal/store may not import tools/jev"}},
		{"the product importing testexec", map[string][]string{"internal/pass": {module + "internal/testexec"}}, false, []string{"internal/pass may not import internal/testexec"}},
		{"a package in no layer", map[string][]string{"internal/tiktok": nil}, false, []string{"internal/tiktok is in no layer; add it to the table in internal/lint/layers_test.go"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			table := layers
			if c.tests {
				table = testTable(layers)
			}
			if got := forbidden(c.graph, table, c.tests); !slices.Equal(got, c.want) {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestCheckIgnore(t *testing.T) {
	may := []string{"internal/secretfile", "internal/datarepo", "internal/lint"}
	seen := map[string]bool{}
	for _, tags := range [][]string{nil, {"-tags", "verify"}} {
		for _, p := range goList(t, tags...) {
			if slices.Contains(may, p.ImportPath) {
				continue
			}
			for _, name := range slices.Concat(p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles) {
				path := filepath.Join(p.Dir, name)
				if seen[path] {
					continue
				}
				seen[path] = true
				b, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if bytes.Contains(b, []byte("check-ignore")) {
					t.Errorf("%s/%s runs git check-ignore; open credential files with secretfile.Open instead", p.ImportPath, name)
				}
			}
		}
	}
}

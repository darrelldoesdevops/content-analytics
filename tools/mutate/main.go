// Command mutate breaks the Go lines a branch changes since its base, one
// small change (a mutant) at a time, and runs the tests that run that line,
// including through binaries the tests build. A mutant that those tests still
// pass survived: mutate names its file, line and change, and exits 1. A line
// may excuse a harmless change with //nomutant:<change> <reason> at its end.
package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const usage = "usage: mutate [-base REF] [-tags TAGS] [-workers N]"

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "mutate:", err)
		os.Exit(1)
	}
}

type options struct {
	base, tags string
	workers    int
}

func run(args []string, w io.Writer) (err error) {
	fs := flag.NewFlagSet("mutate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o options
	fs.StringVar(&o.base, "base", "origin/main", "the branch the changed lines are counted from, through its merge base with HEAD")
	fs.StringVar(&o.tags, "tags", "", "comma-separated build tags the tests also build with, such as verify")
	fs.IntVar(&o.workers, "workers", runtime.NumCPU(), "test runs at once")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 {
		return errors.New(usage)
	}
	start := time.Now()
	base, err := output(nil, "git", "merge-base", o.base, "HEAD")
	if err != nil {
		return fmt.Errorf("no merge base with %s; in CI, check out with fetch-depth: 0: %w", o.base, err)
	}
	since := fmt.Sprintf("the Go lines changed since %s (%.7s)", o.base, strings.TrimSpace(base))
	lines, err := changedLines(o.base)
	if err != nil || len(lines) == 0 {
		return printf(w, err, "mutate: no mutants in %s\n", since)
	}
	pkgs, err := loadPackages(o.tags)
	if err != nil {
		return err
	}
	all, excused, err := collect(lines, pkgs)
	if err != nil || len(all) == 0 {
		return printf(w, err, "mutate: no mutants in %s; %d excused\n", since, excused)
	}
	tmp, err := os.MkdirTemp("", "mutate-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, removeAll(tmp)) }()
	suites, err := baseline(all, pkgs, o.workers, tmp)
	if err != nil {
		return err
	}
	results := make([]result, len(all))
	each(len(all), o.workers, func(i int) { results[i] = test(all[i], suites, filepath.Join(tmp, strconv.Itoa(i)), pkgs.root) })
	count := map[verdict]int{}
	var report []string
	for i, r := range results {
		if r.err != nil {
			return fmt.Errorf("%s: %w", all[i], r.err)
		}
		count[r.verdict]++
		switch r.verdict {
		case unrun:
			report = append(report, fmt.Sprintf("%s; no test runs this line", all[i]))
		case survived:
			report = append(report, fmt.Sprintf("%s; the tests of %s run it and still pass", all[i], strings.Join(r.ran, ", ")))
		}
	}
	took := time.Since(start).Round(time.Second)
	if len(report) == 0 {
		return printf(w, nil, "mutate: tests caught all %d mutants in %s; %d did not build, %d excused, %s\n", count[caught], since, count[unbuilt], excused, took)
	}
	if err := printf(w, nil, "%s\n", strings.Join(report, "\n")); err != nil {
		return err
	}
	return fmt.Errorf("%d of %d mutants survived in %s (%s). Add a test that fails on each one; if a change is truly harmless, %s",
		len(report), len(report)+count[caught], since, took, exceptionHelp)
}

func printf(w io.Writer, err error, format string, args ...any) error {
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, format, args...)
	return err
}

func collect(lines map[string]map[int]bool, pkgs *packages) (all []mutant, excused int, err error) {
	for _, file := range sortedKeys(lines) {
		p := pkgs.of(file)
		if p == nil {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			return nil, 0, err
		}
		ms, n, err := mutants(file, src, lines[file])
		if err != nil {
			return nil, 0, err
		}
		for i := range ms {
			ms[i].pkg = p.ImportPath
		}
		all, excused = append(all, ms...), excused+n
	}
	return all, excused, nil
}

func output(env []string, name string, args ...string) (string, error) {
	var stderr bytes.Buffer
	cmd := exec.Command(name, args...)
	cmd.Env = env
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

var hunk = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

func changedLines(base string) (map[string]map[int]bool, error) {
	diff, err := output(nil, "git", "-c", "core.quotePath=false", "diff", "--merge-base", base, "-U0", "--no-color", "--no-ext-diff", "--diff-filter=AMR", "--", "*.go")
	if err != nil {
		return nil, err
	}
	out := map[string]map[int]bool{}
	file := ""
	for line := range strings.Lines(diff) {
		line = strings.TrimRight(line, "\n")
		if name, ok := strings.CutPrefix(line, "+++ "); ok {
			file = strings.TrimPrefix(name, "b/")
			continue
		}
		m := hunk.FindStringSubmatch(line)
		if m == nil || !mutable(file) {
			continue
		}
		first, _ := strconv.Atoi(m[1])
		n := 1
		if m[2] != "" {
			n, _ = strconv.Atoi(m[2])
		}
		for i := first; i < first+n; i++ {
			mark(out, file, i)
		}
	}
	untracked, err := output(nil, "git", "-c", "core.quotePath=false", "ls-files", "--others", "--exclude-standard", "--", "*.go")
	if err != nil {
		return nil, err
	}
	for _, file := range strings.Fields(untracked) {
		if !mutable(file) {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			return nil, err
		}
		for i := range bytes.Count(src, []byte("\n")) + 1 {
			mark(out, file, i+1)
		}
	}
	return out, nil
}

func mark(lines map[string]map[int]bool, file string, line int) {
	if lines[file] == nil {
		lines[file] = map[int]bool{}
	}
	lines[file][line] = true
}

func mutable(file string) bool {
	if !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
		return false
	}
	dirs := strings.Split(filepath.ToSlash(filepath.Dir(file)), "/")
	if dirs[0] == "tools" {
		return false
	}
	return !slices.ContainsFunc(dirs, func(d string) bool {
		return d == "testdata" || strings.HasPrefix(d, "_") || (strings.HasPrefix(d, ".") && d != ".")
	})
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

type pkg struct {
	ImportPath, Dir                    string
	GoFiles, TestGoFiles, XTestGoFiles []string
	Imports, TestImports, XTestImports []string
}

type packages struct {
	byPath map[string]*pkg
	root   string
}

func loadPackages(tags string) (*packages, error) {
	root, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	ps := &packages{byPath: map[string]*pkg{}, root: root}
	builds := [][]string{nil}
	if tags != "" {
		builds = append(builds, []string{"-tags", tags})
	}
	for _, flags := range builds {
		args := append(append([]string{"list", "-e", "-json=ImportPath,Dir,GoFiles,TestGoFiles,XTestGoFiles,Imports,TestImports,XTestImports"}, flags...), "./...")
		out, err := output(nil, "go", args...)
		if err != nil {
			return nil, err
		}
		dec := json.NewDecoder(strings.NewReader(out))
		for dec.More() {
			var p pkg
			if err := dec.Decode(&p); err != nil {
				return nil, err
			}
			ps.merge(&p)
		}
	}
	return ps, nil
}

func (ps *packages) merge(p *pkg) {
	had := ps.byPath[p.ImportPath]
	if had == nil {
		ps.byPath[p.ImportPath] = p
		return
	}
	for _, f := range []struct{ to, from *[]string }{
		{&had.GoFiles, &p.GoFiles}, {&had.TestGoFiles, &p.TestGoFiles}, {&had.XTestGoFiles, &p.XTestGoFiles},
		{&had.Imports, &p.Imports}, {&had.TestImports, &p.TestImports}, {&had.XTestImports, &p.XTestImports},
	} {
		for _, s := range *f.from {
			if !slices.Contains(*f.to, s) {
				*f.to = append(*f.to, s)
			}
		}
	}
}

func (ps *packages) of(file string) *pkg {
	abs := filepath.Join(ps.root, file)
	for _, p := range ps.byPath {
		if p.Dir == filepath.Dir(abs) && slices.Contains(p.GoFiles, filepath.Base(abs)) {
			return p
		}
	}
	return nil
}

func (ps *packages) testing(targets map[string]bool) []string {
	var out []string
	for _, path := range sortedKeys(ps.byPath) {
		p := ps.byPath[path]
		if len(p.TestGoFiles)+len(p.XTestGoFiles) == 0 {
			continue
		}
		seen := map[string]bool{}
		queue := append(append([]string{path}, p.TestImports...), p.XTestImports...)
		for len(queue) > 0 {
			next := queue[0]
			queue = queue[1:]
			if q := ps.byPath[next]; q != nil && !seen[next] {
				seen[next] = true
				queue = append(queue, q.Imports...)
			}
		}
		for t := range targets {
			if seen[t] {
				out = append(out, path)
				break
			}
		}
	}
	return out
}

func each(n, workers int, f func(i int)) {
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, n) {
		wg.Go(func() {
			for i := range next {
				f(i)
			}
		})
	}
	for i := range n {
		next <- i
	}
	close(next)
	wg.Wait()
}

func removeAll(dir string) error {
	if os.RemoveAll(dir) == nil {
		return nil
	}
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.IsDir() {
			_ = os.Chmod(path, 0o700)
		}
		return nil
	})
	return os.RemoveAll(dir)
}

func goEnv(tmp string, flags ...string) []string {
	kept := slices.DeleteFunc(strings.Fields(os.Getenv("GOFLAGS")), func(f string) bool {
		return strings.HasPrefix(f, "-overlay=") || strings.HasPrefix(f, "-cover")
	})
	return append(os.Environ(), "GOFLAGS="+strings.Join(append(append(kept, "-modcacherw"), flags...), " "), "TMPDIR="+tmp, "GOTMPDIR="+tmp)
}

func baseline(all []mutant, pkgs *packages, workers int, tmp string) ([]*suite, error) {
	targets := map[string]bool{}
	for _, m := range all {
		targets[m.pkg] = true
	}
	coverpkg := "-coverpkg=" + strings.Join(sortedKeys(targets), ",")
	paths := pkgs.testing(targets)
	suites := make([]*suite, len(paths))
	errs := make([]error, len(paths))
	each(len(paths), workers, func(i int) {
		dir := filepath.Join(tmp, "cover-"+strconv.Itoa(i))
		bins := filepath.Join(dir, "bin")
		profile := filepath.Join(dir, "profile")
		if errs[i] = os.MkdirAll(bins, 0o700); errs[i] != nil {
			return
		}
		env := append(goEnv(dir, "-cover", coverpkg), "GOCOVERDIR="+bins)
		start := time.Now()
		v, err := goTest(env, 10*time.Minute, coverpkg, "-coverprofile="+profile, paths[i])
		if err == nil && v != survived {
			err = fmt.Errorf("the tests of %s fail before any mutation; run go test %s", paths[i], paths[i])
		}
		if err != nil {
			errs[i] = err
			return
		}
		s := &suite{path: paths[i], took: time.Since(start), blocks: map[string][]block{}}
		errs[i] = s.read(profile)
		if entries, _ := os.ReadDir(bins); errs[i] == nil && len(entries) > 0 {
			if _, errs[i] = output(nil, "go", "tool", "covdata", "textfmt", "-i="+bins, "-o="+profile+"-bin"); errs[i] == nil {
				errs[i] = s.read(profile + "-bin")
			}
		}
		suites[i] = s
	})
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	slices.SortFunc(suites, func(a, b *suite) int { return int(a.took - b.took) })
	return suites, nil
}

type verdict int

const (
	survived verdict = iota
	unrun
	caught
	unbuilt
)

type result struct {
	verdict verdict
	ran     []string
	err     error
}

func test(m mutant, suites []*suite, dir, root string) result {
	var runs []*suite
	for _, s := range suites {
		if s.runs(m) {
			runs = append(runs, s)
		}
	}
	if len(runs) == 0 {
		return result{verdict: unrun}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return result{err: err}
	}
	defer func() { _ = removeAll(dir) }()
	mutated := filepath.Join(dir, filepath.Base(m.file))
	overlay := filepath.Join(dir, "overlay.json")
	replace, err := json.Marshal(map[string]map[string]string{"Replace": {filepath.Join(root, m.file): mutated}})
	if err == nil {
		err = os.WriteFile(mutated, m.src, 0o600)
	}
	if err == nil {
		err = os.WriteFile(overlay, replace, 0o600)
	}
	if err != nil {
		return result{err: err}
	}
	env := goEnv(dir, "-overlay="+overlay)
	var ran []string
	for _, s := range runs {
		v, err := goTest(env, 3*s.took+30*time.Second, s.path)
		if err != nil || v != survived {
			return result{verdict: v, err: err}
		}
		ran = append(ran, s.path)
	}
	return result{verdict: survived, ran: ran}
}

type testEvent struct {
	Action, FailedBuild string
}

func goTest(env []string, timeout time.Duration, args ...string) (verdict, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout+time.Minute)
	defer cancel()
	args = append([]string{"test", "-json", "-count=1", "-vet=off", "-failfast", "-timeout=" + timeout.String()}, args...)
	cmd := exec.CommandContext(ctx, "go", args...)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 10 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	if err := cmd.Start(); err != nil {
		return 0, err
	}
	v := survived
	scan := bufio.NewScanner(stdout)
	scan.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for v == survived && scan.Scan() {
		var e testEvent
		if json.Unmarshal(scan.Bytes(), &e) != nil {
			continue
		}
		switch {
		case e.Action == "build-fail" || (e.Action == "fail" && e.FailedBuild != ""):
			v = unbuilt
		case e.Action == "fail":
			v = caught
		}
	}
	if v != survived {
		cancel()
	}
	_, _ = io.Copy(io.Discard, stdout)
	err = cmd.Wait()
	switch {
	case v != survived:
		return v, nil
	case ctx.Err() != nil:
		return caught, nil
	case err != nil:
		return 0, fmt.Errorf("go %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return survived, nil
}

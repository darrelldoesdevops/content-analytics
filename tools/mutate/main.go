// Command mutate breaks the Go lines a branch changes since its base, one
// small change (a mutant) at a time, and runs the tests that run that line,
// including through binaries the tests build. A mutant that those tests still
// pass survived: mutate names its file, line and change, and exits 1. A line
// may excuse a harmless change with //nomutant:<change> <reason> at its end.
// Every build goes to a Go cache inside mutate's temp folder, so the shared
// cache does not grow. The temp folder is deleted at the end of every run;
// SIGINT or SIGTERM first stops every test run, and further ones wait for the
// deletion, so only SIGKILL leaves the folder.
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
	"os/signal"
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

const usage = "usage: mutate [-base REF] [-tags TAGS] [-workers N], N at least 1"

var (
	errStopped   = errors.New("stopped by a signal")
	errGenerated = errors.New("generated code")
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, os.Args[1:], os.Stdout)
	stop()
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, "mutate:", err)
		os.Exit(1)
	}
}

type options struct {
	base, tags string
	workers    int
}

func run(ctx context.Context, args []string, w io.Writer) (err error) {
	fs := flag.NewFlagSet("mutate", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var o options
	fs.StringVar(&o.base, "base", "origin/main", "the branch the changed lines are counted from, through its merge base with HEAD")
	fs.StringVar(&o.tags, "tags", "", "comma-separated build tags the tests also build with, such as verify")
	fs.IntVar(&o.workers, "workers", runtime.NumCPU(), "test runs at once")
	if err := fs.Parse(args); err != nil || fs.NArg() > 0 || o.workers < 1 {
		return errors.New(usage)
	}
	start := time.Now()
	base, err := output(ctx, nil, "git", "merge-base", o.base, "HEAD")
	if err != nil {
		return fmt.Errorf("no merge base with %s; in CI, check out with fetch-depth: 0: %w", o.base, err)
	}
	since := fmt.Sprintf("the Go lines changed since %s (%.7s)", o.base, strings.TrimSpace(base))
	lines, err := changedLines(ctx, o.base)
	if err != nil || len(lines) == 0 {
		return printf(w, err, "mutate: no mutants in %s\n", since)
	}
	tmp, err := os.MkdirTemp("", "mutate-")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, removeAll(tmp)) }()
	cache := filepath.Join(tmp, "gocache")
	pkgs, err := loadPackages(ctx, o.tags, cache)
	if err != nil {
		return err
	}
	all, excused, skipped, err := collect(lines, pkgs, o.tags)
	err = errors.Join(err, printf(w, nil, "%s", lineList(skipped)))
	if err != nil || len(all) == 0 {
		return printf(w, err, "mutate: no mutants in %s; %d excused\n", since, excused)
	}
	suites, err := baseline(ctx, all, pkgs, o.workers, cache, tmp)
	if err != nil {
		return err
	}
	results := make([]result, len(all))
	each(ctx, len(all), o.workers, func(i int) {
		results[i] = test(ctx, all[i], suites, cache, filepath.Join(tmp, strconv.Itoa(i)), pkgs.root)
	})
	if ctx.Err() != nil {
		return errStopped
	}
	return report(w, all, results, since, excused, start)
}

func report(w io.Writer, all []mutant, results []result, since string, excused int, start time.Time) error {
	count := map[verdict]int{}
	var failed, skipped []string
	untested := 0
	for i, r := range results {
		if r.err != nil {
			untested++
			failed = append(failed, fmt.Sprintf("%s; could not be tested: %v", all[i], r.err))
			continue
		}
		count[r.verdict]++
		switch r.verdict {
		case unrun:
			failed = append(failed, fmt.Sprintf("%s; no test runs this line", all[i]))
		case survived:
			failed = append(failed, fmt.Sprintf("%s; the tests of %s run it and still pass", all[i], strings.Join(r.ran, ", ")))
		case unbuilt:
			skipped = append(skipped, fmt.Sprintf("%s; did not build, so no test checked it: %s", all[i], r.why))
		case hung:
			skipped = append(skipped, fmt.Sprintf("%s; counted as caught: %s", all[i], r.why))
		}
	}
	took := time.Since(start).Round(time.Second)
	if err := printf(w, nil, "%s", lineList(skipped)); err != nil {
		return err
	}
	if len(failed) == 0 {
		return printf(w, nil, "mutate: tests caught all %d mutants in %s; %d did not build, %d excused, %s\n", count[caught]+count[hung], since, count[unbuilt], excused, took)
	}
	if err := printf(w, nil, "%s", lineList(failed)); err != nil {
		return err
	}
	survivors := len(failed) - untested
	return fmt.Errorf("%d of %d mutants survived in %s (%s); %d did not build, %d could not be tested. Add a test that fails on each one; if a change is truly harmless, %s",
		survivors, survivors+count[caught]+count[hung], since, took, count[unbuilt], untested, exceptionHelp)
}

func lineList(lines []string) string {
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

func printf(w io.Writer, err error, format string, args ...any) error {
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(w, format, args...)
	return err
}

func collect(lines map[string]map[int]bool, pkgs *packages, tags string) (all []mutant, excused int, skipped []string, err error) {
	for _, file := range sortedKeys(lines) {
		p := pkgs.of(file)
		if p == nil {
			skipped = append(skipped, fmt.Sprintf("%s: not mutated: no package in the default build or -tags %q includes this file", file, tags))
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			return nil, 0, nil, err
		}
		ms, n, err := mutants(file, src, lines[file])
		if errors.Is(err, errGenerated) {
			skipped = append(skipped, fmt.Sprintf("%s: not mutated: generated code", file))
			continue
		}
		if err != nil {
			return nil, 0, nil, err
		}
		for i := range ms {
			ms[i].pkg = p.ImportPath
		}
		all, excused = append(all, ms...), excused+n
	}
	return all, excused, skipped, nil
}

func output(ctx context.Context, env []string, name string, args ...string) (string, error) {
	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = env
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

var hunk = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

func changedLines(ctx context.Context, base string) (map[string]map[int]bool, error) {
	diff, err := output(ctx, nil, "git", "-c", "core.quotePath=false", "diff", "--merge-base", base, "-U0", "--inter-hunk-context=0",
		"--no-color", "--no-ext-diff", "--no-relative", "--src-prefix=a/", "--dst-prefix=b/", "--diff-filter=AMR", "--", "*.go")
	if err != nil {
		return nil, err
	}
	out := map[string]map[int]bool{}
	file, header := "", false
	for line := range strings.Lines(diff) {
		line = strings.TrimRight(line, "\n")
		name, isName := strings.CutPrefix(line, "+++ ")
		m := hunk.FindStringSubmatch(line)
		switch {
		case strings.HasPrefix(line, "diff --git "):
			file, header = "", true
		case isName && header:
			name = strings.TrimSuffix(name, "\t")
			if unquoted, err := strconv.Unquote(name); err == nil {
				name = unquoted
			}
			file = strings.TrimPrefix(name, "b/")
		case m != nil:
			header = false
			first, _ := strconv.Atoi(m[1])
			n := 1
			if m[2] != "" {
				n, _ = strconv.Atoi(m[2])
			}
			for i := first; i < first+n && mutable(file); i++ {
				mark(out, file, i)
			}
		}
	}
	untracked, err := output(ctx, nil, "git", "ls-files", "-z", "--others", "--exclude-standard", "--", "*.go")
	if err != nil {
		return nil, err
	}
	for _, file := range strings.Split(untracked, "\x00") {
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
	ImportPath, Dir, Name              string
	GoFiles, TestGoFiles, XTestGoFiles []string
	Imports, TestImports, XTestImports []string
}

type packages struct {
	byPath map[string]*pkg
	root   string
}

func loadPackages(ctx context.Context, tags, cache string) (*packages, error) {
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
		args := append(append([]string{"list", "-e", "-json=ImportPath,Dir,Name,GoFiles,TestGoFiles,XTestGoFiles,Imports,TestImports,XTestImports"}, flags...), "./...")
		out, err := output(ctx, append(os.Environ(), "GOCACHE="+cache), "go", args...)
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
		if len(p.TestGoFiles)+len(p.XTestGoFiles) > 0 && ps.reaches(append(append([]string{path}, p.TestImports...), p.XTestImports...), targets) {
			out = append(out, path)
		}
	}
	return out
}

func (ps *packages) mains(targets map[string]bool) []string {
	var out []string
	for _, path := range sortedKeys(ps.byPath) {
		if ps.byPath[path].Name == "main" && ps.reaches([]string{path}, targets) {
			out = append(out, path)
		}
	}
	return out
}

func (ps *packages) reaches(from []string, targets map[string]bool) bool {
	seen := map[string]bool{}
	for queue := from; len(queue) > 0; queue = queue[1:] {
		p := ps.byPath[queue[0]]
		if p == nil || seen[p.ImportPath] {
			continue
		}
		if targets[p.ImportPath] {
			return true
		}
		seen[p.ImportPath] = true
		queue = append(queue, p.Imports...)
	}
	return false
}

func each(ctx context.Context, n, workers int, f func(i int)) {
	next := make(chan int)
	var wg sync.WaitGroup
	for range min(workers, n) {
		wg.Go(func() {
			for i := range next {
				f(i)
			}
		})
	}
	for i := 0; i < n && ctx.Err() == nil; i++ {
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

func goEnv(cache, tmp string, flags ...string) []string {
	kept := slices.DeleteFunc(strings.Fields(os.Getenv("GOFLAGS")), func(f string) bool {
		return strings.HasPrefix(f, "-overlay=") || strings.HasPrefix(f, "-cover")
	})
	return append(os.Environ(), "GOFLAGS="+strings.Join(append(append(kept, "-modcacherw"), flags...), " "), "GOCACHE="+cache, "TMPDIR="+tmp, "GOTMPDIR="+tmp)
}

func baseline(ctx context.Context, all []mutant, pkgs *packages, workers int, cache, tmp string) ([]*suite, error) {
	targets := map[string]bool{}
	for _, m := range all {
		targets[m.pkg] = true
	}
	coverpkg := "-coverpkg=" + strings.Join(append(sortedKeys(targets), pkgs.mains(targets)...), ",")
	paths := pkgs.testing(targets)
	suites := make([]*suite, len(paths))
	errs := make([]error, len(paths))
	each(ctx, len(paths), workers, func(i int) {
		suites[i], errs[i] = cover(ctx, paths[i], coverpkg, cache, filepath.Join(tmp, "cover-"+strconv.Itoa(i)))
	})
	if ctx.Err() != nil {
		return nil, errStopped
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	slices.SortFunc(suites, func(a, b *suite) int { return int(a.took - b.took) })
	return suites, nil
}

func cover(ctx context.Context, path, coverpkg, cache, dir string) (*suite, error) {
	profile := filepath.Join(dir, "profile")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	env := goEnv(cache, dir, "-cover", coverpkg)
	start := time.Now()
	v, why, err := goTest(ctx, env, 10*time.Minute, coverpkg, "-coverprofile="+profile, path)
	if err != nil {
		return nil, err
	}
	if v != survived {
		return nil, fmt.Errorf("the tests of %s fail before any mutation; run go test %s:\n%s", path, path, why)
	}
	s := &suite{path: path, took: time.Since(start), blocks: map[string][]block{}}
	return s, s.read(profile)
}

type verdict int

const (
	_ verdict = iota
	survived
	unrun
	caught
	unbuilt
	hung
)

type result struct {
	verdict verdict
	ran     []string
	why     string
	err     error
}

func test(ctx context.Context, m mutant, suites []*suite, cache, dir, root string) result {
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
	env := goEnv(cache, dir, "-overlay="+overlay)
	var ran []string
	for _, s := range runs {
		v, why, err := testWithin(ctx, env, s.path, 3*s.took+30*time.Second)
		if err != nil || v != survived {
			return result{verdict: v, why: why, err: err}
		}
		ran = append(ran, s.path)
	}
	return result{verdict: survived, ran: ran}
}

func testWithin(ctx context.Context, env []string, path string, limit time.Duration) (verdict, string, error) {
	v, why, err := goTest(ctx, env, limit, path)
	if v != hung {
		return v, why, err
	}
	v, why, err = goTest(ctx, env, 3*limit, path)
	if v == hung {
		why = fmt.Sprintf("the tests of %s ran past %s, then past %s", path, limit, 3*limit)
	}
	return v, why, err
}

type testEvent struct {
	Action, FailedBuild, Output string
}

func goTest(ctx context.Context, env []string, timeout time.Duration, args ...string) (verdict, string, error) {
	limited, cancel := context.WithTimeout(ctx, timeout+time.Minute)
	defer cancel()
	args = append([]string{"test", "-json", "-count=1", "-vet=off", "-failfast", "-timeout=" + timeout.String()}, args...)
	cmd := exec.CommandContext(limited, "go", args...)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 10 * time.Second
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, "", err
	}
	if err := cmd.Start(); err != nil {
		return 0, "", err
	}
	v, why, timedOut := survived, "", false
	var printed []string
	scan := bufio.NewScanner(stdout)
	scan.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for v == survived && scan.Scan() {
		var e testEvent
		if json.Unmarshal(scan.Bytes(), &e) != nil {
			continue
		}
		switch {
		case e.Action == "output":
			printed = append(printed[max(0, len(printed)-14):], e.Output)
			timedOut = timedOut || strings.HasPrefix(e.Output, "panic: test timed out after ")
		case e.Action == "build-output" && why == "" && !strings.HasPrefix(e.Output, "#"):
			why = strings.TrimSpace(e.Output)
		case e.FailedBuild != "":
			v = unbuilt
		case e.Action == "fail" && timedOut:
			v, why = hung, strings.TrimSpace(strings.Join(printed, ""))
		case e.Action == "fail":
			v, why = caught, strings.TrimSpace(strings.Join(printed, ""))
		}
	}
	if v != survived {
		cancel()
	}
	_, _ = io.Copy(io.Discard, stdout)
	err = cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return 0, "", errStopped
	case v != survived:
		return v, why, nil
	case limited.Err() != nil:
		return hung, "", nil
	case err != nil:
		return 0, "", fmt.Errorf("go %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return survived, "", nil
}

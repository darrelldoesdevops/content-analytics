package lint

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/constant"
	"go/token"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/darrelldoesdevops/content-analytics/internal/testexec"
)

var (
	madeBySetup     = []string{"data"}
	notRepoPaths    = []string{"origin/main", "research/<name>", "darrelldoesdevops/content-analytics"}
	builtinCommands = []string{"code-review", "loop", "schedule", "steward"}
)

var (
	caCommandRE  = regexp.MustCompile(`^ca ([a-z][a-z0-9-]*)(\s|$)`)
	slashNameRE  = regexp.MustCompile(`^/([a-z0-9][a-z0-9-]*)`)
	kebabRE      = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	placeholder  = regexp.MustCompile(`<[^>]*>|…`)
	lineSuffixRE = regexp.MustCompile(`:\d+(-\d+)?$`)
	linkRE       = regexp.MustCompile(`\]\(\s*<?([^)\s>]+)>?(\s+"[^"]*")?\s*\)`)
	separatorRE  = regexp.MustCompile(`^\|[\s:|-]+$`)
)

func TestDocsPointAtWhatExists(t *testing.T) {
	root := filepath.Join("..", "..")
	out, err := testexec.Command(t, "git", "-C", root, "ls-files", "-z").Output()
	if err != nil {
		t.Fatal(err)
	}
	tracked := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	docs := map[string]string{}
	for _, f := range tracked {
		if strings.HasSuffix(f, ".md") {
			b, err := os.ReadFile(filepath.Join(root, f))
			if err != nil {
				t.Fatal(err)
			}
			docs[f] = string(b)
		}
	}
	if docs["AGENTS.md"] == "" || docs["docs/agents/factory.md"] == "" {
		t.Fatalf("git ls-files found %d files without AGENTS.md or docs/agents/factory.md; the test is not reaching the repo", len(tracked))
	}
	for _, p := range docProblems(docs, tracked, registeredCommands(t)) {
		t.Error(p)
	}
}

func registeredCommands(t *testing.T) []string {
	t.Helper()
	names := commandsIn(t, moduleFiles(t), filepath.Join("..", ".."))
	if len(names) < 5 {
		t.Fatalf("found only %d ca commands %v; the test is not reading addCommand in cmd/ca", len(names), names)
	}
	return names
}

func commandsIn(t *testing.T, l *loaded, root string) []string {
	t.Helper()
	var names []string
	for _, f := range l.files {
		if f.pkg != "cmd/ca" || strings.HasSuffix(f.rel, "_test.go") {
			continue
		}
		if ok, err := build.Default.MatchFile(filepath.Join(root, f.pkg), path.Base(f.rel)); err != nil {
			t.Fatal(err)
		} else if !ok {
			continue
		}
		ast.Inspect(f.file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				if isObject(callee(f.info, n.Fun), "cmd/ca", "addCommand") && len(n.Args) > 0 {
					if v := f.info.Types[n.Args[0]].Value; v != nil && v.Kind() == constant.String {
						names = append(names, constant.StringVal(v))
					} else {
						t.Errorf("%s: addCommand's name is not a constant string, so this test cannot read it", f.fset.Position(n.Pos()))
					}
				}
			case *ast.BinaryExpr:
				for _, side := range []ast.Expr{n.X, n.Y} {
					if v := f.info.Types[side].Value; n.Op == token.EQL && v != nil && v.Kind() == constant.String && constant.StringVal(v) == "help" {
						names = append(names, "help")
					}
				}
			}
			return true
		})
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func checksPaths(rel string) bool {
	agentDoc, _ := path.Match("docs/agents/*.md", rel)
	return rel == "AGENTS.md" || rel == "CONTEXT.md" || agentDoc
}

func docProblems(docs map[string]string, tracked, commands []string) []string {
	var problems []string
	for _, rel := range slices.Sorted(maps.Keys(docs)) {
		spans, links := scanMarkdown(docs[rel])
		for _, s := range spans {
			at := fmt.Sprintf("%s:%d: `%s`", rel, s.line, s.text)
			if m := caCommandRE.FindStringSubmatch(s.text); m != nil && !slices.Contains(commands, m[1]) {
				problems = append(problems, fmt.Sprintf("%s: ca has no command %q; the commands registered with addCommand in cmd/ca are %s. Name one of them, or `ca help`", at, m[1], strings.Join(commands, ", ")))
			}
			if checksPaths(rel) {
				if p, ok := spanPath(s); ok && !tracksAll(tracked, p) {
					problems = append(problems, fmt.Sprintf("%s names a path git does not track. Point it at a tracked file or folder, or drop it. A folder `just setup` makes goes in madeBySetup, a git ref or repo name in notRepoPaths (internal/lint/docrefs_test.go)", at))
				}
			}
			if rel == "docs/agents/factory.md" {
				if name, ok := skillName(s); ok && !slices.Contains(tracked, ".agents/skills/"+name+"/SKILL.md") && !slices.Contains(builtinCommands, name) {
					problems = append(problems, fmt.Sprintf("%s names the skill %q, but .agents/skills/%s/SKILL.md is not tracked. Use a skill from .agents/skills/ or add it; a Claude Code built-in command goes in builtinCommands (internal/lint/docrefs_test.go)", at, name, name))
				}
			}
		}
		if !checksPaths(rel) {
			continue
		}
		for _, l := range links {
			target, _, _ := strings.Cut(l.target, "#")
			if target == "" || strings.Contains(target, ":") {
				continue
			}
			p := path.Join(path.Dir(rel), target)
			if p == ".." || strings.HasPrefix(p, "../") || madeBySetupPath(p) {
				continue
			}
			if !tracksAll(tracked, p) {
				problems = append(problems, fmt.Sprintf("%s:%d: the link to %s points at %s, which git does not track. Fix the link or drop it", rel, l.line, l.target, p))
			}
		}
	}
	return problems
}

func madeBySetupPath(p string) bool {
	first, _, _ := strings.Cut(p, "/")
	return slices.Contains(madeBySetup, first)
}

func spanPath(s mdSpan) (string, bool) {
	text := s.text
	switch {
	case text == "" || strings.ContainsAny(text, " \t") || strings.Contains(text, "://"),
		strings.HasPrefix(text, "/") || strings.HasPrefix(text, "~") || strings.HasPrefix(text, "$") || strings.HasPrefix(text, "../"),
		slices.Contains(notRepoPaths, text),
		!strings.Contains(text, "/") && s.column != "Path":
		return "", false
	}
	text, _, _ = strings.Cut(text, "#")
	text = lineSuffixRE.ReplaceAllString(text, "")
	text = strings.ReplaceAll(placeholder.ReplaceAllString(text, "*"), "...", "**")
	text = strings.TrimSuffix(text, "/")
	if text == "" || madeBySetupPath(text) {
		return "", false
	}
	return text, true
}

func tracksAll(tracked []string, p string) bool {
	for _, alt := range expandBraces(p) {
		if !tracks(tracked, alt) {
			return false
		}
	}
	return true
}

func expandBraces(p string) []string {
	open := strings.Index(p, "{")
	end := strings.Index(p[open+1:], "}")
	if open < 0 || end < 0 {
		return []string{p}
	}
	end += open + 1
	var out []string
	for _, alt := range strings.Split(p[open+1:end], ",") {
		out = append(out, expandBraces(p[:open]+alt+p[end+1:])...)
	}
	return out
}

func tracks(tracked []string, p string) bool {
	var re strings.Builder
	re.WriteString("^")
	for i := 0; i < len(p); i++ {
		switch {
		case strings.HasPrefix(p[i:], "**/"):
			re.WriteString("(.*/)?")
			i += 2
		case strings.HasPrefix(p[i:], "**"):
			re.WriteString(".*")
			i++
		case p[i] == '*':
			re.WriteString("[^/]*")
		case p[i] == '?':
			re.WriteString("[^/]")
		default:
			re.WriteString(regexp.QuoteMeta(p[i : i+1]))
		}
	}
	re.WriteString("(/.*)?$")
	match := regexp.MustCompile(re.String())
	return slices.ContainsFunc(tracked, match.MatchString)
}

func skillName(s mdSpan) (string, bool) {
	if m := slashNameRE.FindStringSubmatch(s.text); m != nil {
		return m[1], true
	}
	named := strings.HasPrefix(s.after, " skill") || strings.HasSuffix(s.before, "skill ") ||
		strings.HasPrefix(s.column, "Run by") || s.table && strings.Contains(strings.ToLower(s.heading), "skill")
	return s.text, named && kebabRE.MatchString(s.text)
}

type mdSpan struct {
	line                int
	text, before, after string
	heading, column     string
	table               bool
}

type mdLink struct {
	line   int
	target string
}

func scanMarkdown(md string) ([]mdSpan, []mdLink) {
	var spans []mdSpan
	var links []mdLink
	var fence, heading string
	var columns []string
	inComment := false
	for i, line := range strings.Split(md, "\n") {
		line, inComment = dropComments(line, inComment)
		s := strings.TrimLeft(line, " \t")
		if fence != "" {
			if strings.HasPrefix(s, fence) && strings.TrimSpace(strings.TrimLeft(s, fence[:1])) == "" {
				fence = ""
			}
			continue
		}
		if f := strings.TrimSpace(s); strings.HasPrefix(f, "```") || strings.HasPrefix(f, "~~~") {
			run := f[:len(f)-len(strings.TrimLeft(f, f[:1]))]
			if run[0] == '~' || !strings.Contains(f[len(run):], "`") {
				fence = run
				continue
			}
		}
		if strings.HasPrefix(s, "#") {
			heading = s
		}
		table, header := strings.HasPrefix(s, "|"), false
		switch {
		case !table:
			columns = nil
		case separatorRE.MatchString(strings.TrimSpace(s)):
			continue
		case columns == nil:
			for _, c := range strings.Split(strings.Trim(strings.TrimSpace(s), "|"), "|") {
				columns = append(columns, strings.TrimSpace(c))
			}
			header = true
		}
		plain := []byte(s)
		for j := 0; j < len(s); {
			if s[j] != '`' {
				j++
				continue
			}
			n := len(s[j:]) - len(strings.TrimLeft(s[j:], "`"))
			end := closingRun(s, j+n, n)
			if end < 0 {
				j += n
				continue
			}
			text := s[j+n : end]
			if len(text) >= 2 && text[0] == ' ' && text[len(text)-1] == ' ' && strings.TrimSpace(text) != "" {
				text = text[1 : len(text)-1]
			}
			column := ""
			if idx := strings.Count(s[:j], "|") - 1; table && !header && idx >= 0 && idx < len(columns) {
				column = columns[idx]
			}
			spans = append(spans, mdSpan{line: i + 1, text: text, before: s[:j], after: s[end+n:], heading: heading, column: column, table: table})
			for k := j; k < end+n; k++ {
				plain[k] = ' '
			}
			j = end + n
		}
		for _, m := range linkRE.FindAllStringSubmatch(string(plain), -1) {
			links = append(links, mdLink{i + 1, m[1]})
		}
	}
	return spans, links
}

func dropComments(line string, inComment bool) (string, bool) {
	var out strings.Builder
	for {
		if inComment {
			end := strings.Index(line, "-->")
			if end < 0 {
				return out.String(), true
			}
			line, inComment = line[end+3:], false
			continue
		}
		start := strings.Index(line, "<!--")
		if start < 0 {
			out.WriteString(line)
			return out.String(), false
		}
		out.WriteString(line[:start])
		line, inComment = line[start+4:], true
	}
}

func closingRun(s string, from, n int) int {
	for k := from; k < len(s); {
		if s[k] != '`' {
			k++
			continue
		}
		m := len(s[k:]) - len(strings.TrimLeft(s[k:], "`"))
		if m == n {
			return k
		}
		k += m
	}
	return -1
}

func TestCommandsOnlyFromTheDefaultBuild(t *testing.T) {
	root := t.TempDir()
	gomod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	_, after, _ := strings.Cut(string(gomod), "\ngo ")
	goVersion, _, _ := strings.Cut(after, "\n")
	for rel, src := range map[string]string{
		"go.mod":            "module " + strings.TrimSuffix(module, "/") + "\n\ngo " + goVersion + "\n",
		"cmd/ca/main.go":    "package main\n\nimport (\n\t\"fmt\"\n\t\"os\"\n)\n\nfunc addCommand(name string) { fmt.Println(name) }\n\nfunc main() {\n\taddCommand(\"pass\")\n\tif os.Args[1] == \"help\" {\n\t\treturn\n\t}\n}\n",
		"cmd/ca/verify.go":  "//go:build verify\n\npackage main\n\nfunc init() { addCommand(\"ghost\") }\n",
		"cmd/ca/ignored.go": "//go:build ignore\n\npackage main\n\nfunc init() { addCommand(\"never\") }\n",
	} {
		abs := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(abs, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := commandsIn(t, loadModule(t, root), root), []string{"help", "pass"}; !slices.Equal(got, want) {
		t.Errorf("commands %v, want %v: a command only the verify build or no build registers is not in the ca binary", got, want)
	}
}

func TestDocProblems(t *testing.T) {
	tracked := []string{
		"AGENTS.md", "CONTEXT.md", "GLOSSARY.md", "justfile",
		"docs/agents/factory.md", "docs/agents/issue-tracker.md", "docs/rules.md",
		"docs/_archive/decisions-so-far.md", "internal/pass/pass.go", "internal/youtube/youtube.go", "internal/instagram/instagram.go",
		"testdata/pass/fake/a.json", ".agents/skills/interrogate/SKILL.md", ".agents/skills/tdd/SKILL.md",
		".agents/skills/read-browser-numbers/SKILL.md", ".agents/skills/blast-radius/SKILL.md",
	}
	commands := []string{"help", "pass", "read"}
	for _, c := range []struct {
		name, rel, md string
		want          []string
	}{
		{
			name: "AGENTS.md before #94 still pointed at the archived seed decisions",
			rel:  "AGENTS.md",
			md:   "| Path | What |\n|---|---|\n| `docs/decisions-so-far.md` | Seed decisions carried over from the content creation repo |\n",
			want: []string{"AGENTS.md:3: `docs/decisions-so-far.md` names a path git does not track"},
		},
		{
			name: "a tiktok package that does not exist",
			rel:  "AGENTS.md",
			md:   "| Path | What |\n|---|---|\n| `internal/tiktok/` | One package per source |\n",
			want: []string{"AGENTS.md:3: `internal/tiktok/` names a path git does not track"},
		},
		{
			name: "a typo in a folder git does not track",
			rel:  "AGENTS.md",
			md:   "| Path | What |\n|---|---|\n| `testdat/` | Made-up data |\n\nRead `testdat/pass/fake`.\n",
			want: []string{"AGENTS.md:3: `testdat/`", "AGENTS.md:5: `testdat/pass/fake`"},
		},
		{
			name: "a ca command nobody registered",
			rel:  "GLOSSARY.md",
			md:   "Run `ca bogus --data DIR` first.\n",
			want: []string{"GLOSSARY.md:1: `ca bogus --data DIR`: ca has no command \"bogus\"; the commands registered with addCommand in cmd/ca are help, pass, read"},
		},
		{
			name: "a bare ca command at the end of a line",
			rel:  "GLOSSARY.md",
			md:   "Then run\n`ca bogus`\n",
			want: []string{"GLOSSARY.md:2: `ca bogus`: ca has no command \"bogus\""},
		},
		{
			name: "a typo in a ca command in CONTEXT.md",
			rel:  "CONTEXT.md",
			md:   "| Stage | Check |\n|---|---|\n| Work out | `ca recompte` works every number out again |\n",
			want: []string{"CONTEXT.md:3: `ca recompte`: ca has no command \"recompte\""},
		},
		{
			name: "a renamed root file in a Path column",
			rel:  "AGENTS.md",
			md:   "| Path | What |\n|---|---|\n| `GLOSARY.md` | Words |\n| `justfile` | Checks |\n\nThe `GLOSARY.md` outside the table is a word.\n",
			want: []string{"AGENTS.md:3: `GLOSARY.md` names a path git does not track"},
		},
		{
			name: "globs, braces and package patterns that match nothing",
			rel:  "docs/agents/issue-tracker.md",
			md:   "See `docs/agents/*.md`, `docs/nothing/*.md`, `internal/{youtube,tiktok}/` and `tools/...`.\n",
			want: []string{
				"docs/agents/issue-tracker.md:1: `docs/nothing/*.md`",
				"docs/agents/issue-tracker.md:1: `internal/{youtube,tiktok}/`",
				"docs/agents/issue-tracker.md:1: `tools/...`",
			},
		},
		{
			name: "a link to a file that moved",
			rel:  "docs/agents/factory.md",
			md:   "Rules: [rules](../rules.md), [map](issue-tracker.md#wayfinding), [seed](../decisions-so-far.md), [code](`../x.md`).\n",
			want: []string{"docs/agents/factory.md:1: the link to ../decisions-so-far.md points at docs/decisions-so-far.md"},
		},
		{
			name: "skills that do not exist",
			rel:  "docs/agents/factory.md",
			md: "## Who can run a skill\n\n| Agent | User |\n|---|---|\n| `tdd` | `nosuch` |\n\n## Stages\n\n" +
				"| # | Run by | Writes |\n|---|---|---|\n| 1 | Darrell types `/interrogate <PR>`, then `/gone` | `ready-for-agent` |\n| 2 | `read-browser-numbrs`; see notes | `answer` |\n\n" +
				"Run the `missing` skill, or the skill `blast-radus`. Add `/blast-radus` the same way.\n",
			want: []string{
				"docs/agents/factory.md:5: `nosuch` names the skill \"nosuch\"",
				"docs/agents/factory.md:11: `/gone` names the skill \"gone\"",
				"docs/agents/factory.md:12: `read-browser-numbrs` names the skill \"read-browser-numbrs\"",
				"docs/agents/factory.md:14: `missing` names the skill \"missing\"",
				"docs/agents/factory.md:14: `blast-radus` names the skill \"blast-radus\"",
				"docs/agents/factory.md:14: `/blast-radus` names the skill \"blast-radus\"",
			},
		},
		{
			name: "what is not a path, a command or a skill",
			rel:  "docs/agents/factory.md",
			md: "Not a path: `origin/main`, `research/<name>`, `darrelldoesdevops/content-analytics`, `data/raw/<source>/…`, `data/`, `~/Library/Logs/x.log`, `../other/x.md`, `https://github.com/o/r/internal/tiktok`.\n" +
				"Commands with arguments: `ca pass --fake DIR`, `ca help`, `launchd/install.sh remove`.\n" +
				"Escaped: `` `ca <word>` ``. Words: `ca`, `ready-for-agent`, `SKILL.md`, the skill's `SKILL.md`.\n" +
				"Built in: `/loop`, `/schedule`, `/steward`, `/code-review`, and `read-browser-numbers` skill.\n" +
				"Real paths: `internal/pass`, `internal/pass/`, `internal/...`, `docs/agents/*.md`, `internal/{youtube,instagram}/`, `docs/rules.md#what-only-darrell-approves`, `internal/pass/pass.go:12`, `internal/pass/pass.go:3-9`, `.agents/skills/tdd/SKILL.md`, `docs/_archive/<name>.md`.\n" +
				"Links: [x](https://example.com/a), [y](#stages), [z](../../data/store.sql), [w](mailto:a@b.c).\n" +
				"<!-- `ca bogus` and `internal/tiktok/` in a comment -->\n<!--\n`/gone`\n-->\n" +
				"```\n$ ca bogus\n`internal/tiktok/` and `ca bogus` in example output\n```\n" +
				"~~~md\n`/gone`\n~~~\n",
		},
		{
			name: "paths are checked only in the agent docs",
			rel:  "docs/collectors/youtube.md",
			md:   "Reads `internal/tiktok/` and [x](nowhere.md).\n",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := docProblems(map[string]string{c.rel: c.md}, tracked, commands)
			if len(got) != len(c.want) {
				t.Fatalf("got %d problems, want %d:\n%s", len(got), len(c.want), strings.Join(got, "\n"))
			}
			for i, w := range c.want {
				if !strings.HasPrefix(got[i], w) {
					t.Errorf("problem %d:\n got %s\nwant %s…", i, got[i], w)
				}
			}
		})
	}
}

package lint

import (
	"fmt"
	"go/ast"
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
	caCommandRE = regexp.MustCompile(`^ca ([a-z][a-z0-9-]*)(\s|$)`)
	skillNameRE = regexp.MustCompile(`^/?([a-z0-9][a-z0-9-]*)`)
	kebabRE     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	placeholder = regexp.MustCompile(`<[^>]*>|…`)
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
	var names []string
	for _, f := range moduleFiles(t).files {
		if f.pkg != "cmd/ca" || strings.HasSuffix(f.rel, "_test.go") {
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
	if len(names) < 5 {
		t.Fatalf("found only %d ca commands %v; the test is not reading addCommand in cmd/ca", len(names), names)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func checksPaths(rel string) bool {
	agentDoc, _ := path.Match("docs/agents/*.md", rel)
	return rel == "AGENTS.md" || rel == "CONTEXT.md" || agentDoc
}

func docProblems(docs map[string]string, tracked, commands []string) []string {
	top := map[string]bool{}
	for _, f := range tracked {
		first, _, _ := strings.Cut(f, "/")
		top[first] = true
	}
	var problems []string
	for _, rel := range slices.Sorted(maps.Keys(docs)) {
		for _, s := range codeSpans(docs[rel]) {
			at := fmt.Sprintf("%s:%d: `%s`", rel, s.line, s.text)
			if m := caCommandRE.FindStringSubmatch(s.text); m != nil && !slices.Contains(commands, m[1]) {
				problems = append(problems, fmt.Sprintf("%s: ca has no command %q; the commands registered with addCommand in cmd/ca are %s. Name one of them, or `ca help`", at, m[1], strings.Join(commands, ", ")))
			}
			if checksPaths(rel) {
				if p, ok := docPath(s, top); ok && !tracks(tracked, p) {
					problems = append(problems, fmt.Sprintf("%s names a path git does not track. Point it at a tracked file or folder, or drop it", at))
				}
			}
			if rel == "docs/agents/factory.md" {
				if name, ok := skillName(s); ok && !slices.Contains(tracked, ".agents/skills/"+name+"/SKILL.md") {
					problems = append(problems, fmt.Sprintf("%s names the skill %q, but .agents/skills/%s/SKILL.md is not tracked. Use a skill from .agents/skills/, or add it", at, name, name))
				}
			}
		}
	}
	return problems
}

func docPath(s mdSpan, top map[string]bool) (string, bool) {
	text := s.text
	if text == "" || strings.ContainsAny(text, " \t") || strings.Contains(text, "://") {
		return "", false
	}
	first, _, slash := strings.Cut(text, "/")
	if !top[first] && (!s.pathColumn || slash) {
		return "", false
	}
	return strings.TrimSuffix(placeholder.ReplaceAllString(text, "*"), "/"), true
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
	switch {
	case s.table && strings.Contains(strings.ToLower(s.heading), "skill") && kebabRE.MatchString(s.text),
		s.table && strings.HasPrefix(s.text, "/"),
		strings.HasPrefix(s.after, " skill") && kebabRE.MatchString(s.text):
		if m := skillNameRE.FindStringSubmatch(s.text); m != nil {
			return m[1], true
		}
	}
	return "", false
}

type mdSpan struct {
	line              int
	text, after       string
	heading           string
	table, pathColumn bool
}

func codeSpans(md string) []mdSpan {
	var spans []mdSpan
	var fence, heading string
	pathColumn := false
	for i, line := range strings.Split(md, "\n") {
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
		table := strings.HasPrefix(s, "|")
		firstCellEnd := -1
		if table {
			if end := strings.Index(s[1:], "|"); end >= 0 {
				firstCellEnd = end + 1
				if strings.TrimSpace(s[1:firstCellEnd]) == "Path" {
					pathColumn = true
					continue
				}
			}
		} else {
			pathColumn = false
		}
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
			spans = append(spans, mdSpan{
				line:       i + 1,
				text:       text,
				after:      s[end+n:],
				heading:    heading,
				table:      table,
				pathColumn: pathColumn && j < firstCellEnd,
			})
			j = end + n
		}
	}
	return spans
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

func TestDocProblems(t *testing.T) {
	tracked := []string{
		"AGENTS.md", "CONTEXT.md", "GLOSSARY.md", "justfile",
		"docs/agents/factory.md", "docs/agents/issue-tracker.md", "docs/rules.md",
		"docs/_archive/decisions-so-far.md", "internal/pass/pass.go",
		".agents/skills/interrogate/SKILL.md", ".agents/skills/tdd/SKILL.md",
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
			name: "a ca command nobody registered",
			rel:  "GLOSSARY.md",
			md:   "Run `ca bogus --data DIR` first.\n",
			want: []string{"GLOSSARY.md:1: `ca bogus --data DIR`: ca has no command \"bogus\"; the commands registered with addCommand in cmd/ca are help, pass, read"},
		},
		{
			name: "a renamed root file in a Path column",
			rel:  "AGENTS.md",
			md:   "| Path | What |\n|---|---|\n| `GLOSARY.md` | Words |\n| `justfile` | Checks |\n\nThe `GLOSARY.md` outside the table is a word.\n",
			want: []string{"AGENTS.md:3: `GLOSARY.md` names a path git does not track"},
		},
		{
			name: "a glob that matches nothing",
			rel:  "docs/agents/issue-tracker.md",
			md:   "See `docs/agents/*.md` and `docs/nothing/*.md`.\n",
			want: []string{"docs/agents/issue-tracker.md:1: `docs/nothing/*.md` names a path git does not track"},
		},
		{
			name: "a skill that does not exist",
			rel:  "docs/agents/factory.md",
			md:   "## Who can run a skill\n\n| Agent | User |\n|---|---|\n| `tdd` | `nosuch` |\n\n## Stages\n\n| Run by |\n|---|\n| Darrell types `/interrogate <PR>`, then `/gone` |\n\nRun the `missing` skill.\n",
			want: []string{
				"docs/agents/factory.md:5: `nosuch` names the skill \"nosuch\"",
				"docs/agents/factory.md:11: `/gone` names the skill \"gone\"",
				"docs/agents/factory.md:13: `missing` names the skill \"missing\"",
			},
		},
		{
			name: "what is not a path, a command or a skill",
			rel:  "docs/agents/factory.md",
			md: "Not a path: `origin/main`, `research/<name>`, `data/raw/<source>/…`, `~/Library/Logs/x.log`, `../other/x.md`, `https://github.com/o/r/internal/tiktok`.\n" +
				"Commands with arguments: `ca pass --fake DIR`, `ca help`, `launchd/install.sh remove`.\n" +
				"Escaped: `` `ca <word>` ``. Words: `ca`, `ready-for-agent`, `SKILL.md`. No `/loop` outside a table.\n" +
				"Real paths: `internal/pass`, `internal/pass/`, `docs/agents/*.md`, `.agents/skills/tdd/SKILL.md`, `docs/_archive/<name>.md`.\n" +
				"```\n$ ca bogus\n`internal/tiktok/` and `ca bogus` in example output\n```\n" +
				"~~~md\n`/gone`\n~~~\n",
		},
		{
			name: "paths are checked only in the agent docs",
			rel:  "docs/collectors/youtube.md",
			md:   "Reads `internal/tiktok/`.\n",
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

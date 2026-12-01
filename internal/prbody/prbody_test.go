package prbody

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const good = "## Why\nA reviewer could not tell what was run.\n\n## What changed\n- `ca prbody` checks the body.\n\n## Verification\n`just check`: just check passed\n\n```\n$ ca show t01 --data testdata/t01\nt01  3 pieces\n```\n"

func TestCheck(t *testing.T) {
	for _, c := range []struct {
		name, body string
		want       []string
	}{
		{"the three required headings and a fenced block pass", good, nil},
		{"all six headings in order pass",
			"## Why\nx\n## What changed\nx\n## Scope\nx\n## Tradeoffs\nx\n## Blast Radius\nx\n## Verification\n~~~\nok\n~~~\n", nil},
		{"CRLF line endings pass", strings.ReplaceAll(good, "\n", "\r\n"), nil},
		{"headings match whatever their case", strings.Replace(good, "## What changed", "## What Changed", 1), nil},
		{"a fenced block inside <details> under Verification passes",
			"## Why\nx\n## What changed\nx\n## Verification\n<details><summary>output</summary>\n\n```\nok\n```\n</details>\n", nil},
		{"<details> named in a sentence does not collapse the rest",
			strings.Replace(good, "- `ca prbody` checks the body.", "- Long output goes in `<details>`.", 1), nil},
		{"an empty body names all three required headings", "",
			[]string{"missing ## Why", "missing ## What changed", "missing ## Verification"}},
		{"a body saying only just check passed",
			"## Verification\njust check passed\n",
			[]string{"missing ## Why", "missing ## What changed", "## Verification has no fenced code block"}},
		{"a missing What changed is named",
			"## Why\nx\n## Verification\n```\nok\n```\n",
			[]string{"missing ## What changed"}},
		{"headings out of order are named",
			"## What changed\nx\n## Why\nx\n## Verification\n```\nok\n```\n",
			[]string{"## Why comes after ## What changed"}},
		{"Scope after Verification is out of order",
			good + "## Scope\nx\n",
			[]string{"## Scope comes after ## Verification"}},
		{"a repeated heading is named",
			good + "## Why\nagain\n",
			[]string{"## Why appears more than once", "## Why comes after ## Verification"}},
		{"a fenced block in another section does not count for Verification",
			"## Why\nx\n## What changed\n```\nok\n```\n## Verification\njust check passed\n",
			[]string{"## Verification has no fenced code block"}},
		{"a fence inside an HTML comment does not count",
			"## Why\nx\n## What changed\nx\n## Verification\n<!--\n```\nok\n```\n-->\n",
			[]string{"## Verification has no fenced code block"}},
		{"a heading inside a fenced block is not a heading",
			"## Why\nx\n## Verification\n```\n## What changed\n```\n",
			[]string{"missing ## What changed"}},
		{"an unknown heading ends Verification",
			"## Why\nx\n## What changed\nx\n## Verification\njust check passed\n## Notes\n```\nok\n```\n",
			[]string{"## Verification has no fenced code block"}},
		{"41 lines outside <details> is over the limit",
			good + strings.Repeat("filler\n", 41-strings.Count(strings.TrimRight(good, "\n"), "\n")-1),
			[]string{"the body has 41 lines outside <details> blocks; the limit is 40"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			assertProblems(t, Check(c.body), c.want)
		})
	}

	t.Run("40 lines pass, with any number inside <details> and HTML comments", func(t *testing.T) {
		filler := strings.Repeat("filler\n", 40-strings.Count(strings.TrimRight(good, "\n"), "\n")-1)
		body := good + filler + "<details>\n<summary>full output</summary>\n\n```\n" +
			strings.Repeat("output\n", 200) + "```\n</details>\n<!--\n" + strings.Repeat("hint\n", 50) + "-->\n\n\n"
		assertProblems(t, Check(body), nil)
	})

	t.Run("nested <details> stay collapsed until the outer one closes", func(t *testing.T) {
		filler := strings.Repeat("filler\n", 40-strings.Count(strings.TrimRight(good, "\n"), "\n")-1)
		body := good + filler + "<details>\n<details>\ninner\n</details>\n" + strings.Repeat("still hidden\n", 20) + "</details>\n"
		assertProblems(t, Check(body), nil)
	})

	t.Run("the pull request template lacks only the Verification block", func(t *testing.T) {
		tmpl, err := os.ReadFile(filepath.Join("..", "..", ".github", "pull_request_template.md"))
		if err != nil {
			t.Fatal(err)
		}
		assertProblems(t, Check(string(tmpl)), []string{"## Verification has no fenced code block"})
	})
}

func assertProblems(t *testing.T, got, want []string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d problems %q, want %d %q", len(got), got, len(want), want)
	}
	for i := range want {
		if !strings.HasPrefix(got[i], want[i]) {
			t.Errorf("problem %d is %q, want it to start with %q", i, got[i], want[i])
		}
	}
}

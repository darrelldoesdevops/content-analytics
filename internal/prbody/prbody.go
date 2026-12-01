// Package prbody checks a pull request body against the opening-a-pr
// playbook: the required headings, the playbook's heading order, a fenced
// block under Verification, and at most MaxLines lines outside <details>
// blocks. HTML comments are dropped first, since they do not render.
package prbody

import (
	"fmt"
	"regexp"
	"strings"
)

var Headings = []string{"Why", "What changed", "Scope", "Tradeoffs", "Blast Radius", "Verification"}

var Required = []string{"Why", "What changed", "Verification"}

const MaxLines = 40

var htmlComment = regexp.MustCompile(`(?s)<!--.*?-->`)

type line struct {
	text           string
	inFence, fence bool
	inDetails      bool
}

// Check returns one problem per broken rule, each naming what to fix, or nil
// when body follows the playbook.
func Check(body string) []string {
	lines := scan(body)
	var problems []string

	seen := map[string]bool{}
	var order []string
	sections := map[string][]line{}
	current := ""
	for _, l := range lines {
		name, ok := heading(l)
		if !ok {
			if current != "" {
				sections[current] = append(sections[current], l)
			}
			continue
		}
		current = ""
		canon := known(name)
		if canon == "" {
			continue
		}
		if seen[canon] {
			problems = append(problems, fmt.Sprintf("## %s appears more than once", canon))
		}
		seen[canon] = true
		order = append(order, canon)
		current = canon
	}

	for _, r := range Required {
		if !seen[r] {
			problems = append(problems, fmt.Sprintf("missing ## %s", r))
		}
	}

	for i := 1; i < len(order); i++ {
		if index(order[i]) < index(order[i-1]) {
			problems = append(problems, fmt.Sprintf("## %s comes after ## %s; the order is %s",
				order[i], order[i-1], strings.Join(Headings, ", ")))
		}
	}

	if seen["Verification"] && !hasFence(sections["Verification"]) {
		problems = append(problems, "## Verification has no fenced code block: add the commands run against testdata/ and their trimmed output")
	}

	if n := visible(lines); n > MaxLines {
		problems = append(problems, fmt.Sprintf("the body has %d lines outside <details> blocks; the limit is %d, so move long output into <details>", n, MaxLines))
	}
	return problems
}

func scan(body string) []line {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	body = htmlComment.ReplaceAllString(body, "")
	body = strings.TrimRight(body, " \t\n")
	if body == "" {
		return nil
	}
	var out []line
	var marker string
	depth := 0
	for _, text := range strings.Split(body, "\n") {
		l := line{text: text, inFence: marker != ""}
		trimmed := strings.TrimLeft(text, " ")
		switch {
		case marker != "":
			if strings.HasPrefix(trimmed, marker) && strings.Trim(trimmed, marker[:1]+" \t") == "" {
				marker = ""
			}
		case strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~"):
			marker = trimmed[:len(trimmed)-len(strings.TrimLeft(trimmed, trimmed[:1]))]
			l.fence = true
		}
		lower := strings.ToLower(strings.TrimSpace(text))
		l.inDetails = depth > 0
		if !l.inFence && !l.fence {
			if strings.HasPrefix(lower, "<details") {
				depth++
				l.inDetails = true
			}
			if depth > 0 && strings.Contains(lower, "</details>") {
				depth--
			}
		}
		out = append(out, l)
	}
	return out
}

func heading(l line) (string, bool) {
	if l.inFence || l.fence || l.inDetails {
		return "", false
	}
	rest, ok := strings.CutPrefix(l.text, "## ")
	if !ok {
		return "", false
	}
	return strings.TrimSpace(strings.TrimRight(strings.TrimSpace(rest), "#")), true
}

func known(name string) string {
	for _, h := range Headings {
		if strings.EqualFold(h, name) {
			return h
		}
	}
	return ""
}

func index(name string) int {
	for i, h := range Headings {
		if h == name {
			return i
		}
	}
	return -1
}

func hasFence(section []line) bool {
	for _, l := range section {
		if l.fence {
			return true
		}
	}
	return false
}

func visible(lines []line) int {
	n := 0
	for _, l := range lines {
		if !l.inDetails {
			n++
		}
	}
	return n
}

package jev

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// MaxPurpose is the most bytes of stated purpose sent; a longer one is cut.
const MaxPurpose = 4_000

const cutNote = "\n... [purpose cut]"

var hidden = regexp.MustCompile(`(?s)<!--.*?(?:-->|\z)|(?m)^ {0,3}\[[^\]\n]+\]:[ \t]*\S[^\n]*$`)

// Purpose is a pull request's stated purpose: its title, then its "## Why"
// section without what GitHub hides: comments, an unclosed comment to the
// end, and link reference definitions such as [//]: # (note). It is empty
// when the body has no Why section with text.
func Purpose(title, body string) string {
	body = hidden.ReplaceAllString(strings.ReplaceAll(body, "\r\n", "\n"), "")
	var why []string
	in, fence := false, ""
	for line := range strings.SplitSeq(body, "\n") {
		stripped := strings.TrimLeft(line, " ")
		switch {
		case fence != "":
			if strings.HasPrefix(stripped, fence) && strings.Trim(stripped, fence[:1]+" \t") == "" {
				fence = ""
			}
		case strings.HasPrefix(stripped, "```"), strings.HasPrefix(stripped, "~~~"):
			fence = stripped[:len(stripped)-len(strings.TrimLeft(stripped, stripped[:1]))]
		}
		if fence == "" && (strings.HasPrefix(line, "## ") || strings.HasPrefix(line, "# ")) {
			name := strings.TrimSpace(strings.TrimRight(strings.TrimSpace(strings.TrimLeft(line, "#")), "#"))
			in = strings.HasPrefix(line, "## ") && strings.EqualFold(name, "why")
			continue
		}
		if in {
			why = append(why, line)
		}
	}
	text := strings.TrimSpace(strings.Join(why, "\n"))
	if text == "" {
		return ""
	}
	if title = strings.TrimSpace(title); title != "" {
		text = title + "\n\n" + text
	}
	if len(text) > MaxPurpose {
		text = strings.ToValidUTF8(text[:MaxPurpose-len(cutNote)], "") + cutNote
	}
	return text
}

// SetPurpose sends the stated purpose as state.purpose. With none, each
// question that needs one is not asked and is listed in NoPurpose.
func (req *Request) SetPurpose(purpose string) {
	req.State.Purpose = purpose
	if purpose != "" {
		return
	}
	req.Asked = slices.DeleteFunc(req.Asked, func(q Question) bool {
		if q.NeedsPurpose {
			delete(req.Questions, q.ID)
			req.NoPurpose = append(req.NoPurpose, q.ID)
		}
		return q.NeedsPurpose
	})
}

func notAsked(ids []string) string {
	var b strings.Builder
	for _, id := range ids {
		fmt.Fprintf(&b, "\n**%s not asked**: the pull request states no purpose (no `## Why` section with text), so it does not block.\n", id)
	}
	return b.String()
}

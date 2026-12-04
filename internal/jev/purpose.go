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

var (
	hiddenStart = regexp.MustCompile("(`+)|<!--|<\\?|<!\\[CDATA\\[|<![A-Za-z]")
	backticks   = regexp.MustCompile("`+")
	linkRef     = regexp.MustCompile(`^ {0,3}\[[^\]\n]+\]:[ \t]*\S`)
	hiddenEnd   = map[string]string{"<!--": "-->", "<?": "?>", "<![CDATA[": "]]>"}
)

// Purpose is a pull request's stated purpose: its title, then its "## Why"
// section as the pr-body check reads it. Why ends at the next "## " heading
// outside fenced blocks and <details>. What GitHub hides outside fenced
// blocks and code spans is dropped: comments, processing instructions,
// declarations and CDATA, an unclosed one to the end of the body, and link
// reference definitions such as [//]: # (note). It is empty when the body
// has no Why section with text.
func Purpose(title, body string) string {
	var why []string
	in, fence, depth := false, "", 0
	for line := range strings.SplitSeq(visible(body), "\n") {
		inFence := fence != ""
		fence = fenceAfter(fence, line)
		code := inFence || fence != ""
		lower := strings.ToLower(strings.TrimSpace(line))
		inDetails := depth > 0
		if !code {
			if strings.HasPrefix(lower, "<details") {
				depth++
			}
			if depth > 0 && strings.Contains(lower, "</details>") {
				depth--
			}
		}
		if !code && !inDetails && strings.HasPrefix(line, "## ") {
			in = strings.EqualFold(strings.TrimSpace(strings.TrimRight(strings.TrimSpace(line[3:]), "#")), "why")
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

func fenceAfter(fence, line string) string {
	stripped := strings.TrimLeft(line, " ")
	switch {
	case fence != "":
		if strings.HasPrefix(stripped, fence) && strings.Trim(stripped, fence[:1]+" \t") == "" {
			return ""
		}
		return fence
	case strings.HasPrefix(stripped, "```"), strings.HasPrefix(stripped, "~~~"):
		return stripped[:len(stripped)-len(strings.TrimLeft(stripped, stripped[:1]))]
	}
	return ""
}

func visible(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	var b strings.Builder
	fence, start := "", true
	for i := 0; i < len(body); {
		if body[i] == '\n' {
			b.WriteByte('\n')
			i, start = i+1, true
			continue
		}
		eol := len(body)
		if n := strings.IndexByte(body[i:], '\n'); n >= 0 {
			eol = i + n
		}
		line := body[i:eol]
		if start {
			start = false
			if next := fenceAfter(fence, line); fence != "" || next != "" {
				fence = next
				b.WriteString(line)
				i = eol
				continue
			}
			if linkRef.MatchString(line) {
				i = eol
				continue
			}
		}
		m := hiddenStart.FindStringSubmatchIndex(line)
		if m == nil {
			b.WriteString(line)
			i = eol
			continue
		}
		if m[2] >= 0 {
			end := m[1]
			for _, r := range backticks.FindAllStringIndex(line[m[1]:], -1) {
				if r[1]-r[0] == m[3]-m[2] {
					end = m[1] + r[1]
					break
				}
			}
			b.WriteString(line[:end])
			i += end
			continue
		}
		b.WriteString(line[:m[0]])
		closer, ok := hiddenEnd[line[m[0]:m[1]]]
		if !ok {
			closer = ">"
		}
		n := strings.Index(body[i+m[1]:], closer)
		if n < 0 {
			break
		}
		i += m[1] + n + len(closer)
	}
	return b.String()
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

"""Fail when the pull request body in the event JSON at argv[1] does not follow .github/pull_request_template.md.

The JSON's pull_request.labels decide whether ## For Darrell is required.
"""
import json
import re
import sys

HEADINGS = ["For Darrell", "Why", "What changed", "Scope", "Tradeoffs", "Blast Radius", "Verification"]
REQUIRED = ["Why", "What changed", "Verification"]
WORD = re.compile(r"<[^>]*>|&(?:[A-Za-z]+|#\d+|#x[\dA-F]+);|(?:https?://|www\.)\S*|\b(?:TBD|TODO|N/A)\b|([^\W_]+)", re.I)
WHY_WORDS = 3
HIDDEN_START = re.compile(r"(`+)|<!--|<\?|<!\[CDATA\[|<![A-Za-z]")
HIDDEN_END = {"<!--": "-->", "<?": "?>", "<![CDATA[": "]]>"}
LINK_REF = re.compile(r" {0,3}\[[^\]\n]+\]:[ \t]*\S")
NEEDS_DARRELL = "needs-darrell"
PARTS = ["What changes for Darrell", "What could go wrong", "How we would notice"]
PART_WORDS = 3
FOR_DARRELL = (f"## For Darrell, in plain words with no code, with three parts that each start with their name and a colon "
               f"and hold at least {PART_WORDS} words: " + ", ".join(PARTS))
NAMES = {p.lower(): p for p in PARTS}
CODE = re.compile(r"`|<(?:code|pre)", re.I)
CODE_INDENT = 4
MAX_LINES = 40
PROSE = ["For Darrell", "Why", "What changed"]
MAX_WORDS = 25
PROTECTED = re.compile(r"(`+).+?\1|\]\([^)]*\)|<?https?://[^\s<>)]*[^\s<>).,;:!?]>?|\b(?:e\.g|i\.e|vs|cf)\.", re.I)
SKIPPED = re.compile(r"\||#+\s|<")
LIST_ITEM = re.compile(r"([-*+]|\d+[.)])\s+")
JUST_CHECK = re.compile(r"([$>]\s*)?(just check\b.*|0 issues\.|(ok|\?)\s+\S+\s+([\d.]+s|\(cached\)|\[no test files\]))?")


def sentences(lines):
    chunks, chunk = [], []
    for line in lines + [""]:
        line = line.strip().lstrip(">").strip()
        item = LIST_ITEM.match(line)
        if not line or item or SKIPPED.match(line):
            chunks.append(" ".join(chunk))
            chunk = []
        if item:
            line = line[item.end():]
        if line and not SKIPPED.match(line):
            chunk.append(line)
    for chunk in chunks:
        saved = []
        masked = PROTECTED.sub(lambda m: saved.append(m[0]) or f"\0{len(saved) - 1}\0", chunk)
        for sentence in re.split(r"(?<=[.!?])\s+", masked):
            words = sum(bool(re.search(r"\w", w)) for w in sentence.split())
            yield words, re.sub(r"\0(\d+)\0", lambda m: saved[int(m[1])], sentence)


def fence_after(fence, line):
    stripped = line.lstrip(" ")
    if fence:
        return "" if stripped.startswith(fence) and not stripped.strip(fence[0] + " \t") else fence
    if stripped.startswith(("```", "~~~")):
        return stripped[: len(stripped) - len(stripped.lstrip(stripped[0]))]
    return ""


def shown(body):
    """Drop what GitHub hides, outside fences and code spans, as internal/jev/purpose.go does."""
    body = body.replace("\r\n", "\n")
    out, fence, start, i = [], "", True, 0
    while i < len(body):
        if body[i] == "\n":
            out.append("\n")
            i, start = i + 1, True
            continue
        eol = body.find("\n", i)
        eol = len(body) if eol < 0 else eol
        line = body[i:eol]
        if start:
            start = False
            after = fence_after(fence, line)
            if fence or after:
                fence = after
                out.append(line)
                i = eol
                continue
            if LINK_REF.match(line):
                i = eol
                continue
        m = HIDDEN_START.search(line)
        if not m:
            out.append(line)
            i = eol
            continue
        if m[1]:
            end = next((m.end() + r.end() for r in re.finditer("`+", line[m.end():]) if len(r[0]) == len(m[1])), m.end())
            out.append(line[:end])
            i += end
            continue
        out.append(line[: m.start()])
        closer = HIDDEN_END.get(m[0], ">")
        end = body.find(closer, i + m.end())
        if end < 0:
            break
        i = end + len(closer)
    return "".join(out)


def part_words(lines):
    words, part = {}, None
    for line in lines:
        line = line.strip()
        item = LIST_ITEM.match(line)
        name, colon, rest = line[item.end() if item else 0:].replace("**", "").partition(":")
        name = NAMES.get(name.strip().lower())
        if colon and name:
            part, line = name, rest
            words.setdefault(part, 0)
        if part:
            words[part] += word_count(line)
    return words


def word_count(text):
    return sum(m[1] is not None for m in WORD.finditer(text))


def code_lines(lines):
    found, bullet = [], None
    for line in lines:
        text = line.expandtabs(CODE_INDENT)
        stripped = text.lstrip()
        indent = len(text) - len(stripped)
        item = LIST_ITEM.match(stripped)
        is_bullet = bool(item) and word_count(stripped[item.end():])
        nested = bullet is not None and (is_bullet or indent >= bullet) and indent < bullet + CODE_INDENT
        block = bool(stripped) and indent >= CODE_INDENT and not nested
        if block or CODE.search(line):
            found.append(line.strip())
        bullet = indent + item.end(1) + min(item.end() - item.end(1), CODE_INDENT) if is_bullet and not block else None
    return found


def problems(body, labels):
    body = shown(body).rstrip()
    found, sections, current, evidence, prose = [], {}, None, [], {}
    out, visible, fence, depth = [], 0, "", 0
    for text in body.split("\n") if body else []:
        in_fence = bool(fence)
        fence = fence_after(fence, text)
        opens_fence = not in_fence and bool(fence)
        lower = text.strip().lower()
        in_details = depth > 0
        if not in_fence and not opens_fence:
            if lower.startswith("<details"):
                depth += 1
                in_details = True
            if depth and "</details>" in lower:
                depth -= 1
        visible += not in_details
        if not (in_fence or opens_fence or in_details) and text.startswith("## "):
            name = text[3:].strip().rstrip("#").strip()
            current = next((h for h in HEADINGS if h.lower() == name.lower()), None)
            if current:
                if current in found:
                    out.append(f"## {current} appears more than once")
                found.append(current)
            continue
        if current:
            sections.setdefault(current, []).append(opens_fence)
        if current in PROSE and not (in_fence or opens_fence or in_details):
            prose.setdefault(current, []).append(text)
        if current == "Verification" and in_fence and fence:
            evidence.append(text.strip())
    out += [f"missing ## {h}" for h in REQUIRED if h not in found]
    why_words = sum(m[1] is not None for line in prose.get("Why", []) for m in WORD.finditer(line))
    if "Why" in found and why_words < WHY_WORDS:
        out.append(f"## Why needs at least {WHY_WORDS} words that state the purpose; JEV PR-001 reads it. "
                   "The template's hint, hidden text and placeholders such as TBD or N/A do not count")
    if NEEDS_DARRELL in labels and "For Darrell" not in found:
        out.append(f"the {NEEDS_DARRELL} label is set, so the body needs {FOR_DARRELL}")
    elif NEEDS_DARRELL in labels:
        lines = prose.get("For Darrell", [])
        words = part_words(lines)
        missing = [p for p in PARTS if p not in words]
        thin = [p for p in PARTS if p in words and words[p] < PART_WORDS]
        gaps = []
        if missing:
            gaps.append(f"these have no line that starts with their name and a colon: {', '.join(missing)}")
        if thin:
            gaps.append(f"these have fewer than {PART_WORDS} words: {', '.join(thin)}")
        if gaps:
            out.append(f"the {NEEDS_DARRELL} label is set, so the body needs {FOR_DARRELL}; {'; '.join(gaps)}")
        code = ["a fenced block"] if any(sections.get("For Darrell", [])) else []
        code += code_lines(lines)
        if code:
            out.append(f"## For Darrell holds code, which Darrell does not read; say it in plain words: {'; '.join(code)}")
    for prev, cur in zip(found, found[1:]):
        if HEADINGS.index(cur) < HEADINGS.index(prev):
            out.append(f"## {cur} comes after ## {prev}; the order is {', '.join(HEADINGS)}")
    if "Verification" in found and not any(sections.get("Verification", [])):
        out.append("## Verification has no fenced code block: add the commands run against testdata/ and their trimmed output")
    elif "Verification" in found and all(JUST_CHECK.fullmatch(line) for line in evidence):
        out.append("## Verification's fenced blocks show only `just check`: add the commands run against testdata/ for each changed feature and their trimmed output")
    for name, lines in prose.items():
        out += [f"## {name} has a {n}-word sentence; split it to at most {MAX_WORDS} words: {s}" for n, s in sentences(lines) if n > MAX_WORDS]
    if visible > MAX_LINES:
        out.append(f"the body has {visible} lines outside <details> blocks; the limit is {MAX_LINES}, so move long output into <details>")
    return out


if __name__ == "__main__":
    with open(sys.argv[1], encoding="utf-8") as f:
        pr = json.load(f).get("pull_request")
    if pr is None:
        sys.exit(f"{sys.argv[1]} is not a pull_request event payload")
    found = problems(pr.get("body") or "", {label["name"] for label in pr.get("labels") or []})
    if found:
        print("the pull request body does not follow .github/pull_request_template.md:")
        print("\n".join(f"- {p}" for p in found))
        sys.exit(1)
    print("the pull request body follows .github/pull_request_template.md")

"""Fail when the pull request body in the event JSON at argv[1] does not follow .github/pull_request_template.md."""
import json
import re
import sys

HEADINGS = ["Why", "What changed", "Scope", "Tradeoffs", "Blast Radius", "Verification"]
REQUIRED = ["Why", "What changed", "Verification"]
WORD = re.compile(r"<[^>]*>|&(?:[A-Za-z]+|#\d+);|([^\W_]+)")
WHY_WORDS = 3
HIDDEN = re.compile(r"<!--.*?(?:-->|\Z)|^ {0,3}\[[^\]\n]+\]:[ \t]*\S[^\n]*$", re.S | re.M)
MAX_LINES = 40
PROSE = ["Why", "What changed"]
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


def problems(body):
    body = HIDDEN.sub("", body.replace("\r\n", "\n")).rstrip()
    found, sections, current, evidence, prose = [], {}, None, [], {}
    out, visible, fence, depth = [], 0, "", 0
    for text in body.split("\n") if body else []:
        stripped = text.lstrip(" ")
        in_fence, opens_fence = bool(fence), False
        if fence:
            if stripped.startswith(fence) and not stripped.strip(fence[0] + " \t"):
                fence = ""
        elif stripped.startswith(("```", "~~~")):
            fence = stripped[: len(stripped) - len(stripped.lstrip(stripped[0]))]
            opens_fence = True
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
    found = problems(pr.get("body") or "")
    if found:
        print("the pull request body does not follow .github/pull_request_template.md:")
        print("\n".join(f"- {p}" for p in found))
        sys.exit(1)
    print("the pull request body follows .github/pull_request_template.md")

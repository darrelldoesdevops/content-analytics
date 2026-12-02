"""Fail when the pull request body in the event JSON at argv[1] does not follow .github/pull_request_template.md."""
import json
import re
import sys

HEADINGS = ["Why", "What changed", "Scope", "Tradeoffs", "Blast Radius", "Verification"]
REQUIRED = ["Why", "What changed", "Verification"]
MAX_LINES = 40
JUST_CHECK = re.compile(r"([$>]\s*)?(just check\b.*|0 issues\.|(ok|\?)\s+\S+\s+([\d.]+s|\(cached\)|\[no test files\]))?")


def problems(body):
    body = re.sub(r"<!--.*?-->", "", body.replace("\r\n", "\n"), flags=re.S).rstrip()
    found, sections, current, evidence = [], {}, None, []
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
        if current == "Verification" and in_fence and fence:
            evidence.append(text.strip())
    out += [f"missing ## {h}" for h in REQUIRED if h not in found]
    for prev, cur in zip(found, found[1:]):
        if HEADINGS.index(cur) < HEADINGS.index(prev):
            out.append(f"## {cur} comes after ## {prev}; the order is {', '.join(HEADINGS)}")
    if "Verification" in found and not any(sections.get("Verification", [])):
        out.append("## Verification has no fenced code block: add the commands run against testdata/ and their trimmed output")
    elif "Verification" in found and all(JUST_CHECK.fullmatch(line) for line in evidence):
        out.append("## Verification's fenced blocks show only `just check`: add the commands run against testdata/ for each changed feature and their trimmed output")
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

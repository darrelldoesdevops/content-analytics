"""Print the labels a pull request earns from .github/protected-paths.txt, one per line.

Usage: protected.py [--comment FILE] DIFF LIST...
DIFF is `git diff --no-renames -W BASE...HEAD` output (or - for stdin). Each LIST is a
protected-paths file; patterns from all of them count, so a pull request can't drop one
to dodge it. --comment writes the comment body for Darrell, empty when nothing matched.
"""
import argparse
import re
import sys
from collections import Counter

SUMMARY = "needs-darrell"
ADDITIVE = "contract-additive"
MARKER = "<!-- protected-paths -->"
FAIL = re.compile(r"\b[tb]\.(Error|Errorf|Fatal|Fatalf|Fail|FailNow)\(")
WANT_GOT = re.compile(r"\b(want|got)\w*\b", re.I)
IF = re.compile(r"^\s*(?:\}\s*else\s+)?if\s+(.*?)\s*\{\s*$")
ERR_ONLY = re.compile(r"\w*err\w*\s*!=\s*nil", re.I)


def glob(pattern):
    out, i = "", 0
    while i < len(pattern):
        if pattern.startswith("**/", i):
            out, i = out + "(?:.*/)?", i + 3
        elif pattern.startswith("**", i):
            out, i = out + ".*", i + 2
        else:
            out += {"*": "[^/]*", "?": "[^/]"}.get(pattern[i], re.escape(pattern[i]))
            i += 1
    return re.compile(out + r"\Z")


def read_lists(paths):
    rules = set()
    for path in paths:
        label = SUMMARY
        with open(path, encoding="utf-8") as f:
            for line in f:
                line = line.split("#", 1)[0].strip()
                if line.startswith("[") and line.endswith("]"):
                    label = line[1:-1].strip()
                elif line:
                    kind, _, pattern = line.partition(":") if re.match(r"(existing|assertions|additive):", line) else ("", "", line)
                    rules.add((label, kind, pattern))
    return sorted(rules)


def parse_diff(text):
    files, cur, old = {}, None, 0
    for line in text.splitlines():
        if line.startswith("diff --git "):
            s = line[len("diff --git "):]
            cur = {"new": False, "deleted": False, "hunks": []}
            files[s[2:(len(s) - 1) // 2]] = cur
        elif cur is None:
            continue
        elif line.startswith("new file mode"):
            cur["new"] = True
        elif line.startswith("deleted file mode"):
            cur["deleted"] = True
        elif line.startswith("@@"):
            old = int(re.match(r"@@ -(\d+)", line)[1])
            cur["hunks"].append([])
        elif cur["hunks"] and line[:1] in (" ", "-", "+", ""):
            tag, body = (line[:1] or " "), line[1:]
            cur["hunks"][-1].append((tag, body, old if tag != "+" else None))
            old += tag != "+"
    return files


def indent(s):
    return len(s) - len(s.lstrip("\t "))


def guards_only_err(if_line):
    cond = IF.match(if_line)[1].rsplit(";", 1)[-1].strip()
    return bool(ERR_ONLY.fullmatch(cond))


def assertion_lines(hunks, moved):
    found = []
    for hunk in hunks:
        old = [(body, n, tag) for tag, body, n in hunk if tag != "+"]
        for i, (body, n, tag) in enumerate(old):
            if tag != "-" or not body.strip():
                continue
            if moved[body.strip()]:
                moved[body.strip()] -= 1
                continue
            if WANT_GOT.search(body):
                found.append((n, body))
            elif IF.match(body):
                block = [b for b, _, _ in old[i + 1:] if b.strip()]
                end = next((k for k, b in enumerate(block) if indent(b) <= indent(body)), len(block))
                if not guards_only_err(body) and any(FAIL.search(b) for b in block[:end]):
                    found.append((n, body))
            elif FAIL.search(body):
                outer = next((b for b, _, _ in reversed(old[:i]) if b.strip() and indent(b) < indent(body)), "")
                if not (IF.match(outer) and guards_only_err(outer)):
                    found.append((n, body))
    return found


def judge(files, rules):
    added = Counter(b.strip() for f in files.values() for h in f["hunks"] for t, b, _ in h if t == "+")
    hits = {}
    for path, f in sorted(files.items()):
        for label, kind, pattern in rules:
            if not glob(pattern).match(path) or (kind in ("existing", "assertions") and f["new"]):
                continue
            note = []
            if kind == "assertions":
                note = assertion_lines(f["hunks"], added)
                if not note:
                    continue
            if kind == "additive" and not f["deleted"] and not any(t == "-" for h in f["hunks"] for t, _, _ in h):
                label = ADDITIVE
            hits.setdefault(label, {}).setdefault(path, note)
    labels = set(hits)
    if labels - {ADDITIVE}:
        labels.add(SUMMARY)
    return sorted(labels), hits


def code(s):
    return f"`` {s} ``" if "`" in s else f"`{s}`"


def comment(hits):
    if not hits:
        return ""
    out = [MARKER, "This pull request touches protected paths (`.github/protected-paths.txt`). Each label says where to look:"]
    for label, paths in sorted(hits.items()):
        out += ["", f"**{label}**" + (": only gains lines, so decision #78 lets it through" if label == ADDITIVE else "")]
        for path, note in paths.items():
            out.append(f"- `{path}`")
            out += [f"  - line {n}: {code(body.strip())}" for n, body in note]
    return "\n".join(out) + "\n"


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("--comment")
    ap.add_argument("diff")
    ap.add_argument("lists", nargs="+")
    args = ap.parse_args()
    with (sys.stdin if args.diff == "-" else open(args.diff, encoding="utf-8")) as f:
        files = parse_diff(f.read())
    labels, hits = judge(files, read_lists(args.lists))
    if args.comment:
        with open(args.comment, "w", encoding="utf-8") as f:
            f.write(comment(hits))
    for label in labels:
        print(label)

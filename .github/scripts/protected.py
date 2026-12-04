"""Print the labels a pull request earns from .github/protected-paths.txt, one per line.

Usage: protected.py [--comment FILE] [--base-files FILE] FILES LIST...
FILES is GitHub's changed-file list for the pull request (`gh api --paginate
repos/O/R/pulls/N/files --jq '.[]'`, or - for stdin): raw file names and patches that
.gitattributes cannot hide. --base-files lists the base branch's files, one per line, to
tell an existing test package from a new one; without it every package counts as existing.
--comment writes the comment body for Darrell, empty when nothing matched.
"""
import argparse
import json
import os
import re
import sys

SUMMARY = "needs-darrell"
ADDITIVE = "contract-additive"
MARKER = "<!-- protected-paths -->"
PACKAGE_WIDE = re.compile(r"\bfunc\s+(init|TestMain)\s*\(|\.Skip(Now|f)?\(|\b(os|syscall)\.Exit\(|\bruntime\.Goexit\(")
DECL_START = re.compile(r"(func|type|const)\s")
IMPORT_SPEC = re.compile(r'\s+(\w+\s+)?"[^"]+"')
EXCUSE = re.compile(r"//\s*nomutant\b|// Code generated .* DO NOT EDIT\.\s*$")
QUOTED = 8
CONTROL = re.compile(r"[\x00-\x1f\x7f-\x9f\u2028\u2029]")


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
    return re.compile(out + r"\Z", re.DOTALL)


def read_list(path):
    rules, label = [], SUMMARY
    with open(path, encoding="utf-8", errors="replace") as f:
        for line in f:
            line = line.split("#", 1)[0].strip()
            if line.startswith("[") and line.endswith("]"):
                label = line[1:-1].strip()
            elif line:
                kind, _, pattern = line.partition(":") if re.match(r"(existing|tests|additive|excuses):", line) else ("", "", line)
                rules.append((label, kind, glob(pattern)))
    return rules


def read_files(text):
    files, decoder, i = [], json.JSONDecoder(), 0
    while True:
        while i < len(text) and text[i].isspace():
            i += 1
        if i == len(text):
            return files
        value, i = decoder.raw_decode(text, i)
        files += value if isinstance(value, list) else [value]


def hunks(patch):
    out, old = [], 0
    for line in patch.split("\n"):
        if line.startswith("@@"):
            old = int(re.match(r"@@ -(\d+)", line)[1])
            out.append([])
        elif out and line[:1] in ("+", "-", " "):
            out[-1].append((line[0], line[1:], old))
            old += line[0] != "+"
    return out


def new_declarations(run):
    body = [b for b in run if b.strip()]
    return bool(body) and bool(DECL_START.match(body[0])) and body[-1].rstrip()[-1:] in ("}", ")")


def test_changes(f):
    """The lines that change what an existing test file checks; empty for added test functions only."""
    if f.get("status") == "removed":
        return ["the file is deleted"]
    if f.get("status") == "renamed" and not f.get("changes"):
        return [] if f["filename"].endswith("_test.go") else ["renamed so it is no longer a test file"]
    if f.get("patch") is None:
        return ["GitHub shows no patch (binary or too large), so every line counts as changed"]
    found = []
    for hunk in hunks(f["patch"]):
        run = []
        for tag, body, n in hunk + [(" ", "", 0)]:
            if tag == "+":
                run.append(body)
                continue
            if run and not new_declarations(run):
                found += [f"added inside existing code: {code(b.strip())}" for b in run
                          if b.strip() and not IMPORT_SPEC.fullmatch(b)]
            run = []
            if tag == "-":
                found.append(f"line {n} removed: {code(body.strip())}")
    return found


def package_wide(f):
    return [f"added: {code(body.strip())}" for h in hunks(f.get("patch") or "") for tag, body, _ in h
            if tag == "+" and PACKAGE_WIDE.search(body)]


def mutated(name):
    return name.endswith(".go") and not name.endswith("_test.go") and not name.startswith("tools/")


def excuses(f):
    """Added lines that make the mutation check skip code: a //nomutant: marker or a generated-code header."""
    if not mutated(f["filename"]) or f.get("status") == "removed":
        return []
    if f.get("status") == "renamed" and not f.get("changes") and mutated(f.get("previous_filename", "")):
        return []
    if f.get("patch") is None:
        return ["GitHub shows no patch (binary or too large), so an added excuse cannot be ruled out"]
    return [f"added: {code(body.strip())}" for h in hunks(f["patch"]) for tag, body, _ in h
            if tag == "+" and EXCUSE.search(body)]


def judge(files, rules, test_dirs):
    hits = {}
    for f in files:
        status = f.get("status")
        new = status in ("added", "copied")
        names = [f["filename"]] + ([f["previous_filename"]] if f.get("previous_filename") else [])
        for label, kind, pattern in rules:
            if not any(pattern.match(n) for n in names) or (kind == "existing" and new):
                continue
            note = []
            if kind == "tests":
                if new:
                    existing_package = test_dirs is None or os.path.dirname(f["filename"]) in test_dirs
                    note = package_wide(f) if existing_package else []
                else:
                    note = test_changes(f) + package_wide(f)
                if not note:
                    continue
            if kind == "excuses":
                note = excuses(f)
                if not note:
                    continue
            if kind == "additive" and status in ("added", "modified", "changed") and f.get("patch") is not None \
                    and not any(t == "-" for h in hunks(f["patch"]) for t, _, _ in h):
                label = ADDITIVE
            hits.setdefault(label, {}).setdefault(f["filename"], note)
    labels = set(hits)
    if labels - {ADDITIVE}:
        labels.add(SUMMARY)
    return sorted(labels), hits


def code(s):
    """A Markdown code span that holds s whole: its fence is longer than any backtick run in s,
    and control characters show escaped, so a name cannot close the span or start a new block."""
    s = CONTROL.sub(lambda m: repr(m[0])[1:-1], s)
    fence = "`" * (max(map(len, re.findall("`+", s)), default=0) + 1)
    return f"{fence} {s} {fence}"


def comment(hits):
    if not hits:
        return ""
    out = [MARKER, "This pull request touches protected paths (`.github/protected-paths.txt`). Each label says where to look:"]
    for label, paths in sorted(hits.items()):
        out += ["", f"**{label}**" + (": only gains lines, so decision #78 lets it through" if label == ADDITIVE else "")]
        for path, note in paths.items():
            out.append(f"- {code(path)}")
            out += [f"  - {n}" for n in note[:QUOTED]]
            if len(note) > QUOTED:
                out.append(f"  - and {len(note) - QUOTED} more")
    return "\n".join(out) + "\n"


if __name__ == "__main__":
    ap = argparse.ArgumentParser()
    ap.add_argument("--comment")
    ap.add_argument("--base-files")
    ap.add_argument("files")
    ap.add_argument("lists", nargs="+")
    args = ap.parse_args()
    raw = sys.stdin.buffer.read() if args.files == "-" else open(args.files, "rb").read()
    files = read_files(raw.decode("utf-8", errors="replace"))
    test_dirs = None
    if args.base_files:
        with open(args.base_files, encoding="utf-8", errors="replace") as f:
            test_dirs = {os.path.dirname(p.rstrip("\n")) for p in f if p.rstrip("\n").endswith("_test.go")}
    labels, hits = judge(files, [r for path in args.lists for r in read_list(path)], test_dirs)
    if args.comment:
        with open(args.comment, "w", encoding="utf-8") as f:
            f.write(comment(hits))
    for label in labels:
        print(label)

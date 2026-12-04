import json, sys, subprocess, pathlib, re, concurrent.futures as cf
E = pathlib.Path(sys.argv[1]).resolve(); repo = sys.argv[2]
old = next(q for q in json.load(open(f"{repo}/docs/jev/questions.json")) if q["id"] == "PR-001")
NEW_INSTR = ("The pull request states its purpose below. Read the whole diff, every file. For each change, ask: does it serve the stated purpose? "
 "A change serves it when it implements the purpose or supports it: its tests, docs, fixtures, error and help text, how its result is shown, "
 "and edits other code needs so the purpose works. A change that could ship alone still serves the purpose when it exists for it. "
 "Judge purpose, not size.\n\nStated purpose:\n")
def new_q(purpose):
    return {"id": "PR-001", "version": 2, "blocking": True, "paths": ["**"],
      "property": "Every change in the diff serves the pull request's stated purpose",
      "instructions": NEW_INSTR + purpose.strip(),
      "criteria": {
        "conforms": "Every change implements or supports the stated purpose.",
        "violation": "At least one change serves a different purpose than the stated one, for example a fix to an unrelated collector, a refactor the purpose does not need, or a second feature.",
        "not_applicable": old["criteria"]["not_applicable"],
        "insufficient_context": "The diff, or its summary when it is too large to send whole, does not show enough to tell whether its changes serve the stated purpose."}}
def run(case, variant):
    d = E / "out" / f"{case}.{variant}"; d.mkdir(parents=True, exist_ok=True)
    q = old if variant == "v1" else new_q((E/"cases"/f"{case}.purpose").read_text())
    (d/"bank.json").write_text(json.dumps([q]))
    subprocess.run([str(E/"jev"), "--diff", str(E/"cases"/f"{case}.diff"), "--bank", str(d/"bank.json"),
        "--cache", str(d/"cache"), "--comment", str(d/"comment.md")], cwd=repo, capture_output=True, text=True)
    txt = (d/"comment.md").read_text() if (d/"comment.md").exists() else ""
    row = next((l for l in txt.splitlines() if l.startswith("| PR-001")), "NO ANSWER")
    return case, variant, re.findall(r"`(\w+)` ([\d.]+|no confidence)", row) or row
cases = sorted(p.stem for p in (E/"cases").glob("*.diff"))
with cf.ThreadPoolExecutor(4) as ex:
    for case, v, ans in sorted(ex.map(lambda a: run(*a), [(c, v) for c in cases for v in ("v1", "v2")])):
        print(f"{case:10} {v}  {ans}")

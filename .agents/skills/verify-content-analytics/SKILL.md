---
name: verify-content-analytics
description: Drive the content-analytics `ca` CLI the way Darrell does (ca pass, ca read, ca import-sheet, ca register, ca recompute, ca restore, ca rebuild, ca show, ca serve) against made-up data in testdata/, and capture terminal and git evidence. Use to prove a change to the Daily pass, the store or the CLI works end to end, not just in unit tests.
---

# Verify content-analytics

The surface is one CLI, `ca` (`cmd/ca/`). Each drive is a short-lived command against a scratch data folder, except `ca serve`, which shows the decision page and answers JSON on `127.0.0.1` until stopped ([features/serve.md](features/serve.md)).

Never drive the real `data/` and never use real numbers or tokens. Agent worktrees have no `data/`; work from `testdata/` only. Never run `launchd/install.sh` without `render`: it loads a LaunchAgent that schedules work.

## Launch

From the repo root:

```bash
RUN_ID=$(date +%Y%m%d-%H%M%S)
RUN=_work/verify/$RUN_ID            # _work/ is gitignored; evidence stays here
mkdir -p "$RUN/evidence"
go build -tags verify -o "$RUN/ca" ./cmd/ca   # verification build: adds --fake, --youtube and CA_NOW
DATA=$(.agents/skills/verify-content-analytics/scripts/scratch-data.sh "$PWD/$RUN")
```

Ready when `$RUN/ca` exists and `$DATA` is a clone whose `origin` is `$RUN/remote.git`. A folder that is not a git clone (`DATA=$(mktemp -d)`) also works; `ca` then writes but commits nothing.

## Doctor

```bash
"$RUN/ca" 2>&1 | head -3                        # usage ends with "verification build only"
git -C "$DATA" remote get-url origin            # must be "$PWD/$RUN/remote.git", never GitHub
git -C "$DATA" check-ignore -q store.sqlite && echo ignores-store
```

If `origin` is anything but the scratch `remote.git`, stop: you are pointed at a real data repo.

## Drive

Every command takes `--data "$DATA"`. Times in `ca read --at` are Pacific. The fixtures are dated January 2026, so fix the clock with `CA_NOW` (RFC 3339 or `"YYYY-MM-DD HH:MM"` Pacific) on every command; without it, `ca` uses the machine's clock and nothing in the fixtures is due. Only the verification build reads `CA_NOW` or takes `--fake` or `--youtube`; a `ca` built without `-tags verify` (the one the LaunchAgent runs) has none of them. Seed data is `testdata/t01-sheet.csv` (Batch t01, Posts published Jan 5 and 6, 2026) the fake collector `testdata/pass/fake/`, and the made-up Google `testdata/pass/youtube/`. The feature map is in [`features/`](features/README.md); each file is a recipe.

`$DATA/store.sqlite` is the record and `$DATA/store.sql` its committed dump. Inspect with `sqlite3 -readonly`; write to it with plain `sqlite3` only in the store journeys, and close it before running `ca`.

## Evidence

Save each command's stdout, stderr and exit code to `$RUN/evidence/<feature>-<step>.txt`:

```bash
{ "$RUN/ca" pass --fake testdata/pass/fake --no-push --data "$DATA"; echo "exit=$?"; } >"$RUN/evidence/pass-first.txt" 2>&1
```

Proof standards:

- Drive the CLI, not Go functions or the store file directly, then check side effects with a read-only second view: `git -C "$DATA" log --stat -1`, `git -C "$RUN/remote.git" log -1 main`, `ls "$DATA/raw" "$DATA/runs"`, `sqlite3 -readonly "$DATA/store.sqlite" '<query>'`.
- `--no-push` is the dry-run of pushing. Prove it by checking `remote.git` did not move, not by trusting the flag.
- A missing number must show as `—` or NULL, never 0.

## Cleanup

```bash
find "$RUN/data" "$RUN/remote.git" -delete
find "$RUN" -maxdepth 1 \( -name ca -o -name '*.sqlite' \) -delete
```

Keep `$RUN/evidence/`. Stop a `ca serve` you started first (`kill -INT $SERVE_PID`); nothing else stays running.

## Helpers

- `scripts/scratch-data.sh RUN_DIR` creates `RUN_DIR/remote.git` (a bare repo standing in for GitHub) and `RUN_DIR/data` (its clone, ignoring `store.sqlite`) and prints the data path. It refuses an existing `RUN_DIR/data`.

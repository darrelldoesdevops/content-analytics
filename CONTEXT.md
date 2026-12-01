# The Daily pass

The repeating unit of this repo, run by the one binary `ca` on Darrell's Mac. The record of truth is Raw reads and Call files in `data/`. The store, `data/store.sqlite`, is a working copy that can always be deleted and rebuilt.

Stage order lives here, not in folder names: Go package names can't start with a digit.

| # | Stage | Run by | Reads | Writes | Check |
|---|---|---|---|---|---|
| 1 | Collect | `ca pass` | Platform APIs, Studio exports, checkout | `data/raw/<source>/<YYYY-MM-DD>/…`, `data/runs/<YYYY-MM-DD>.json` | Every Raw read parses. A skipped source says why (for example, an expired login). |
| 2 | Rebuild | `ca rebuild`, and the end of `ca pass` | `data/raw/`, `data/calls/` | `data/store.sqlite` | A rebuild from nothing passes, the contract tables match the description table, and no missing number is stored as 0. |
| 3 | Serve | `ca serve` | `data/store.sqlite` | The page | The verify skill drives it end to end. |

A Call writes a file to `data/calls/` and loads it into the store. After each pass and each Call, the pass commits and pushes inside `data/`. `ca read`, `ca import-sheet` and `ca register` already do this for the Raw reads they write, through `internal/datarepo`: `--no-push` only commits, and a failed push keeps the commit and prints the command to push by hand.

## Outside readers

| Reader | Reads |
|---|---|
| Content creation repo | `../content-analytics/data/store.sqlite` |
| Agents in a worktree | `testdata/`, never `data/` |

## Code checks

`just check` checks the code itself, separate from the stage checks above. `docs/rules.md` lists what it enforces.

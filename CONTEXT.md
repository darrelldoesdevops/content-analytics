# The Daily pass

The repeating unit of this repo, run by the one binary `ca` on Darrell's Mac. The record of truth is Raw reads and Call files in `data/`. The store, `data/store.sqlite`, is a working copy that can always be deleted and rebuilt.

Stage order lives here, not in folder names: Go package names can't start with a digit.

| # | Stage | Run by | Reads | Writes | Check |
|---|---|---|---|---|---|
| 1 | Collect | `ca pass` | Platform APIs, Studio exports, checkout | `data/raw/<source>/<YYYY-MM-DD>/…`, `data/runs/<YYYY-MM-DD>.json` | Every Raw read parses. A skipped source says why (for example, an expired login). |
| 2 | Rebuild | `ca rebuild`, and the end of `ca pass` | `data/raw/`, `data/calls/`, `data/runs/` | `data/store.sqlite` | A rebuild from nothing passes, the contract tables match the description table, and no missing number is stored as 0. |
| 3 | Serve | `ca serve` | `data/store.sqlite` | The page | The verify skill drives it end to end. |

A Call writes a file to `data/calls/` and loads it into the store. After each pass and each Call, the pass commits and pushes inside `data/`. `ca pass`, `ca read`, `ca import-sheet` and `ca register` do this for what they write, through `internal/datarepo`: `--no-push` only commits, and a failed push keeps the commit and prints the command to push by hand.

## How `ca pass` runs

| Step | What happens |
|---|---|
| Catch up | Take the lock (`ca read`, `ca import-sheet` and `ca rebuild` take it too), commit any Raw reads or run records an earlier run left uncommitted (one that does not parse is moved to `data/_damaged/`, reported and never committed; every write is atomic, so a crash leaves only dot-named temp files, which are deleted), and push if `data/` is ahead of its remote. |
| Full or short? | No `data/runs/<today>.json` (Pacific day): a full pass. Otherwise a short pass: retry only sources skipped or failed earlier today, and read only due Check-ins whose limit passes before 9:00 tomorrow. A short pass with nothing to do writes and commits nothing. |
| List | Each collector (`pass.Collector` in `internal/pass`) lists its Posts. A known link (sheet, `ca read --url`, a Batch's `pieces.json`) is that Post; any other is the only Post of its own Piece outside any Batch, until it is linked. |
| Read | Only due Check-ins: past the Check-in's age, inside its limit, the Post has a link, and no collector read serves it while a number it judges is still unread (a views-only `ca read` does not stop the collector). 24h views come from Platform history. |
| Skip | A collector returning `pass.Skip(reason)` (or failing) is recorded as skipped with its reason and last read day; the others still run. |
| Record | `data/runs/<today>.json`, then rebuild (`daily_pass_sources`, `account_totals`), then commit and push in `data/`. A failed rebuild keeps and commits the Raw reads and reports the error. |

No real collector exists yet. `ca pass --fake testdata/pass/fake` runs the made-up one (`internal/fake`); `testdata/pass/fake-expired` is one that is always skipped. `CA_NOW` fixes the clock for verification and is refused when `data/` pushes to a network remote.

### The LaunchAgent

`launchd/com.darrelldoesdevops.content-analytics.pass.plist` starts `caffeinate -i ca pass` at login (`RunAtLoad`, which catches up after a shutdown) and at 9:00, 12:00, 15:00, 18:00 and 21:00 (a slot missed in sleep runs on wake). The first run each day is the full pass; later slots run short passes, so a Post whose 24h Check-in closes before the next morning is still read. Loading the agent runs one pass right away.

| Do | Command |
|---|---|
| Install, or update after pulling | `launchd/install.sh` (needs `just setup` first; builds `ca` into `~/Library/Application Support/content-analytics/`) |
| Remove | `launchd/install.sh remove` |
| Check the plist without loading it | `launchd/install.sh render /tmp/agent.plist` |
| Log | `~/Library/Logs/content-analytics-pass.log` |

## Outside readers

| Reader | Reads |
|---|---|
| Content creation repo | `../content-analytics/data/store.sqlite` |
| Agents in a worktree | `testdata/`, never `data/` |

## Code checks

`just check` checks the code itself, separate from the stage checks above. `docs/rules.md` lists what it enforces.

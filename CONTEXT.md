# The Daily pass

The repeating unit of this repo, run by the one binary `ca` on Darrell's Mac. **The store, `data/store.sqlite`, is the record** ([Whether the store or the Raw read files are the record](https://github.com/darrelldoesdevops/content-analytics/issues/56)).

| Guard | How |
|---|---|
| Reads | Each Raw read is a row in `raw_reads` (numbers in `raw_read_numbers`). Triggers refuse UPDATE, DELETE and any insert over an existing key (REPLACE, INSERT OR REPLACE, upsert) on every record table. A wrong read is corrected by inserting one whose `replaces_id` names it. |
| Worked-out values | `pieces`, `posts`, `numbers`, `observations`, `multiples`, `piece_labels`, `daily_pass_sources`, `checkout_visits` and the catalog are recomputed from the record after every write, or by `ca recompute` after a fix by SQL. Never edit them. |
| Backup | After every write, `ca recompute` included, `data/store.sql` (the record tables, in a fixed order) is committed and pushed with the archived responses. `ca restore` makes `store.sqlite` from it. Every writer refuses when `store.sqlite` is missing beside `store.sql`, and a dump with fewer record rows than the committed one is refused. |
| Response archive | Each response (sheet, typed read, `pieces.json` and `labels.yaml`, collector response) is still saved under `data/raw/` exactly as it arrived. `ca rebuild` imports the archive into a new store: the one-time import, and the second recovery path (it drops what only the store holds: run records, Calls, reads added by SQL). |
| Schema | `PRAGMA user_version` is the contract version; ordered migrations are tracked in `schema_migrations`. Contract tables change only additively without Darrell. Every open waits up to 5 s for a lock. |

Stage order lives here, not in folder names: Go package names can't start with a digit.

| # | Stage | Run by | Reads | Writes | Check |
|---|---|---|---|---|---|
| 1 | Collect | `ca pass`, `ca read`, `ca import-sheet`, `ca register`, `ca link` | Platform APIs, Studio exports, checkout, the content creation repo | Archive under `data/raw/<source>/<YYYY-MM-DD>/…`; rows in the record tables, including `daily_passes` and one `run_records` row per attempt | Every Raw read parses and puts together before it is inserted; a skipped source says why (for example, an expired login). |
| 2 | Recompute | The end of every write, and `ca recompute` | The record tables | The worked-out tables, then `data/store.sql` | A restore from `store.sql` shows the same, the contract tables match the description table, and no missing number is stored as 0. |
| 3 | Serve | `ca serve` | `data/store.sqlite`, read-only | JSON for the home and Piece screens on `127.0.0.1`; the page later | The verify skill drives it end to end. |

A Call is a row in `calls`. After each write, `ca` commits `store.sql` and the archived responses inside `data/` and pushes, through `internal/datarepo`: `--no-push` only commits, and a failed push keeps the commit and prints the command to push by hand.

| Recover | Command |
|---|---|
| Lost or broken `store.sqlite` | `ca restore` (refuses if `store.sqlite` holds rows `store.sql` lacks; `--force` drops them) |
| Lost or broken `store.sql` too | `ca rebuild --force` from `data/raw/` |
| After a fix by SQL | `ca recompute` (recomputes, dumps, commits and pushes) |

## How `ca pass` runs

| Step | What happens |
|---|---|
| Catch up | Take the lock (every command that writes takes it), record and commit any archived response an earlier run left uncommitted (one that does not parse, or that the store will not take, is moved to `data/_damaged/`, reported and never committed; every write is atomic, so a crash leaves only dot-named temp files, which are deleted), dump and commit the store, and push if `data/` is ahead of its remote. |
| Full or short? | No `daily_passes` row for today (Pacific day): a full pass. Otherwise a short pass: retry only sources skipped or failed earlier today, and read only due Check-ins that became due since the full pass or whose limit passes before 9:00 tomorrow. It prints only what it did; `run_records` keeps every attempt (time, source, outcome, reason). A short pass with nothing to do writes and commits nothing. |
| List | Each collector (`pass.Collector` in `internal/pass`) lists its Posts. A known link (sheet, `ca read --url`, `ca link`, a Batch's `pieces.json`) is that Post, on the same Platform only. Any other is the only Post of its own Piece outside any Batch until a `post_links` row links it; loading never matches by time. Each pass links such a Post to the one unlinked Piece on its Platform planned within 15 minutes of its publish time by writing a `planned_time` row (archived under `raw/link/`), so a later sheet cannot undo it; with none or several, a `note:` line says why. `ca link <piece> <platform> <url>` always writes a `by_hand` row, no number; it refuses a link of another Platform, takes over a `planned_time` match, and moves the typed reads of the Post it takes the link from by replacing rows. |
| Read | Only due Check-ins: past the Check-in's age, inside its limit, the Post has a link, and no collector read serves it while a number it judges is still unread (a views-only `ca read` does not stop the collector). 24h views come from Platform history. |
| Skip | A collector returning `pass.Skip(reason)` (or failing) is recorded as skipped with its reason and last read day; the others still run. |
| Record | Each response is archived, then inserted and recomputed in one transaction; a response the store will not take is moved to `data/_damaged/` and the source is recorded as failed. Then the pass's attempts go into `run_records`, `store.sql` is written, and both are committed and pushed in `data/`. |

The real collectors so far are checkout, YouTube and Instagram. Checkout (`internal/checkout`) reads Vercel Web Analytics of production deployments by running `vercel api --scope <team>` through the Vercel CLI's own login, for the team and project in the `VERCEL_*` lines of the repo's ignored `.env` (see `.env.example`). It runs `VERCEL_CLI` from `.env` if set, else `/opt/homebrew/bin/vercel`, else `vercel` on `PATH`, with stdin closed, `CI=1`, no AI-agent markers and a 60-second limit, so the CLI never starts a sign-in; one that prompts anyway is killed. With no `.env`, no CLI, or a CLI that is signed out, prompts for a sign-in, or whose login Vercel refuses, the pass skips checkout and says why (`run vercel login`). Only the JSON body the CLI prints is archived, never its stderr. The YouTube collector (`internal/youtube`) joins every pass when a `client_secret*.json` sits beside `data/`; it signs in with `.yt-token.json` there. The Instagram collector (`internal/instagram`) runs once `.ig-token.json` sits at the repo root beside `data/`. `ca` holds product code only: the made-up collector (`internal/fake`, `ca pass --fake DIR`), the made-up Google for YouTube (`internal/fakeyoutube`, `ca pass --youtube DIR`), the made-up Instagram API (`internal/fake/instagramapi`, `ca pass --instagram-fake DIR`) and the `CA_NOW` clock exist only in the verification build, `go build -tags verify ./cmd/ca`, which the verify skill and tests use. `testdata/pass/fake` reads; `testdata/pass/fake-expired` is always skipped; `testdata/pass/youtube-revoked` refuses the token. A test builds the default `ca` and checks it has none of them.

TikTok, and Instagram profile activity (profile visits, follows) and watch time, have no collector ([#71](https://github.com/darrelldoesdevops/content-analytics/issues/71)): `ca due --browser` lists those due now, read-only, and the `read-browser-numbers` skill reads them in Darrell's signed-in Chrome and records each with `ca read`.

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
| Content creation repo | `../content-analytics/data/store.sqlite` (Calls and every other table by SQL) |
| Agents in a worktree | `testdata/`, never `data/` |

## Code checks

`just check` checks the code itself, separate from the stage checks above. `docs/rules.md` lists what it enforces.

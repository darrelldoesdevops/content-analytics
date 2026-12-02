# Checkout visits

`ca pass` asks Vercel Web Analytics for the checkout page's visitors and page views by running `vercel api ... --raw --scope <team>` through the Vercel CLI's own login; `ca` holds no Vercel token. Every query has `environment=production`, so visits to preview deployments (testing) are not counted. The CLI runs with stdin closed, `CI=1` and no AI-agent markers or `VERCEL_TOKEN`, so it never starts a sign-in; if it prompts for one anyway, `ca` kills it at once. For each whole Pacific day since 2026-11-23 that has no read yet, it uses `visits/aggregate` when the day started within the last 29 days and `visits/count` when it is older. For the total since 2026-11-23 it uses `visits/count`, which is not bounded by the plan's reporting window. Each pass's responses (only the JSON body the CLI prints, never its stderr) are archived as one file under `raw/checkout/<day>/` and inserted into `checkout_reads`, together with the `query.since` Vercel echoes back. They are worked out into `checkout_visits`: one row per day and one `since` row counted against 1,000 visitors. A day with no row for `/` is read as 0. A day Vercel refuses stays `not_read` with the reason. Counts include Darrell's own and QA visits. The verification build never reads `.env` and never runs the real CLI: `--checkout-fake DIR` points the real collector's `VERCEL_CLI` at a made-up Vercel CLI (the `ca` binary run again) over a fixture in `testdata/checkout/`.

## Sub-features

- `checkout-days` asks only for whole days it has no read of: `aggregate` inside 29 days, `count` for older days. A refused older day is kept with its reason and not asked again.
- `checkout-total` reads the total since November 23 from `visits/count` on every full pass (`basis` `vercel_count`). When that count is missing or older than the latest read, the total is the sum of the stored days (`sum_of_days`, with `days_missing`).
- `checkout-skip` skips checkout with its reason in the run record when there is no `.env`, no `VERCEL_TEAM_ID` or `VERCEL_PROJECT_ID`, no CLI, a signed-out CLI, a sign-in prompt or device code, a login Vercel refuses, a scope the CLI cannot use (each says `run \`vercel login\``), a CLI that gives no answer within 60 seconds, or a 429 or 5xx from Vercel; the next slot retries. Nothing is archived and the CLI's stderr is never printed.
- `checkout-rebuild` gives the same `checkout_visits` from `ca rebuild`.

## How to get to it (user POV)

- Darrell runs `vercel login` once. The LaunchAgent's `ca pass` reads `.env` from the repo root and runs `VERCEL_CLI` if set, else `/opt/homebrew/bin/vercel`, else `vercel` on `PATH`. With no `.env`, or one lacking `VERCEL_TEAM_ID` or `VERCEL_PROJECT_ID`, it skips checkout and says what is missing.
- The page and the content creation repo read `checkout_visits`.

## Driving it with the ca CLI

Preconditions: Launch and Doctor from `SKILL.md` passed; `$DATA` holds only `.gitignore`. No seed sheet is needed.

- **First pass.** Run `CA_NOW="2026-11-27 09:00" "$RUN/ca" pass --checkout-fake testdata/checkout/vercel --no-push --data "$DATA"`. Stdout has `checkout: listed 0 Posts; 0 Check-ins due; 5 Raw reads; 1 archived responses`. `sqlite3 -readonly "$DATA/store.sqlite" "SELECT span, from_day, through_day, status, quote(visitors), quote(pageviews), quote(basis), quote(days_missing), quote(goal_visitors) FROM checkout_visits ORDER BY span, from_day"` gives November 23 to 26 as `read` (`31|40`, `22|27`, `0|0`, `18|21`), then `since|2026-11-23|2026-11-27|read|83|103|'vercel_count'|'[]'|1000`. `git -C "$DATA" log --stat -1` holds `raw/checkout/2026-11-27/090000-visits.json` and `store.sql`.
- **Only what it lacks.** Run `CA_NOW="2026-11-28 09:00"` with the same flags. Stdout has `2 Raw reads`, and `grep -o '"span":"[a-z]*","endpoint":"[a-z]*","since":"[^"]*"' "$DATA"/raw/checkout/2026-11-28/*-visits.json` lists only aggregate `2026-11-27` and count `since`.
- **Short pass.** `CA_NOW="2026-11-28 12:00"` with the same flags prints `the Daily pass already ran on 2026-11-28 ...; nothing skipped to retry ...`.
- **Older days from count.** On a fresh `$DATA`, run the first pass, then `CA_NOW="2026-12-27 09:00"` with the same flags. Stdout has `31 Raw reads`. November 27 is read from `count` (`read|12`). November 28's count is refused, so its row is `not_read` with reason `Vercel answered 402 Upgrade to query this range`. The since row is `vercel_count|[]|2026-12-27|104|128`.
- **Rebuild.** `"$RUN/ca" rebuild --force --no-push --data "$DATA"` with the same `CA_NOW`, then the since row query, gives the same row.
- **Refused login.** On a fresh `DATA2=$(mktemp -d)`, run with `testdata/checkout/expired`. Stdout has ``checkout: skipped: Vercel refused the Vercel CLI's login (403); run `vercel login` as an account that can read the checkout project; never read``, and `$DATA2/raw` does not exist. A later pass the same day retries it.
- **Signed out.** With `testdata/checkout/signed-out`, the line is ``checkout: skipped: the Vercel CLI is not logged in or its login expired, and ca never signs in for it; run `vercel login`; never read``. `testdata/checkout/device-code` (a CLI that prints a device code and waits) gives the same line at once.
- **No CLI.** With `testdata/checkout/no-cli`, the line is ``checkout: skipped: no Vercel CLI at /nonexistent/made-up/vercel, the VERCEL_CLI in .env; fix it, then run `vercel login`; never read``.
- **Busy.** With `testdata/checkout/busy`, the line is `checkout: skipped: Vercel answered 503 Response Error for 2026-11-23 visits; the next slot retries; never read`.
- **Missing project.** With `testdata/checkout/no-project`, the line is `checkout: skipped: no VERCEL_PROJECT_ID in .env; never read`.
- **No stderr anywhere.** The made-up CLI prints `made-up-cli-token-1` on stderr every run. `grep -rl made-up-cli-token "$DATA" "$DATA2" "$RUN/evidence"` finds nothing.

## Gotchas

- **First real read:** check whether Vercel snaps days to UTC. Compare `checkout_reads.vercel_since` with `since_at`. A Pacific day starts at `08:00:00Z`, or `07:00:00Z` in daylight time. If Vercel echoes `T00:00:00.000Z`, its day windows are UTC days, the day rows are shifted, and the windows must change.
- The fixtures are dated November and December 2026; set `CA_NOW` on every command.
- Every request passes `--scope` (`VERCEL_SCOPE` from `.env`, else `VERCEL_TEAM_ID`), because the CLI otherwise replaces the query's `teamId` with its own current team.
- Never run the real CLI, or point anything at a real Vercel config, to test this: a signed-out CLI with an agent marker (`CLAUDECODE` and the like) or a terminal starts a device sign-in, and that sign-in can complete on its own in a signed-in browser. The made-up CLI refuses to run unless `CI=1` and no agent marker or `VERCEL_TOKEN` is set, so every test checks the environment `ca` gives it.
- `testdata/checkout/hangs` is a CLI that never answers; it takes the full 60 seconds through `ca pass`, so only the unit test drives it, with a short timeout.
- The made-up Vercel CLI prints a non-JSON line before each JSON answer, like the real one can, and sums the fixture days a window covers. It answers an aggregate window that covers none of them with no rows.
- The Raw reads count includes a refused day's row.
- Without `--checkout-fake` the verification build has no checkout collector, so the other recipes are unchanged.

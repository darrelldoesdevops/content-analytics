# Checkout visits

`ca pass` asks Vercel Web Analytics for the checkout page's visitors and page views. For each whole Pacific day since 2026-11-23 that has no read yet, it uses `visits/aggregate` when the day started within the last 29 days and `visits/count` when it is older. For the total since 2026-11-23 it uses `visits/count`, which is not bounded by the plan's reporting window. Each pass's responses are archived as one file under `raw/checkout/<day>/` and inserted into `checkout_reads`, together with the `query.since` Vercel echoes back. They are worked out into `checkout_visits`: one row per day and one `since` row counted against 1,000 visitors. A day with no row for `/` is read as 0. A day Vercel refuses stays `not_read` with the reason. Counts include Darrell's own and QA visits. The verification build never reads `.env`: `--checkout-fake DIR` points the real collector at a made-up Vercel over a fixture in `testdata/checkout/`.

## Sub-features

- `checkout-days` asks only for whole days it has no read of: `aggregate` inside 29 days, `count` for older days. A refused older day is kept with its reason and not asked again.
- `checkout-total` reads the total since November 23 from `visits/count` on every full pass (`basis` `vercel_count`). When that count is missing or older than the latest read, the total is the sum of the stored days (`sum_of_days`, with `days_missing`).
- `checkout-skip` skips checkout with its reason in the run record when there is no `.env`, a missing or refused key, or a 429 or 5xx from Vercel; the next slot retries. Nothing is archived and the key is never printed.
- `checkout-rebuild` gives the same `checkout_visits` from `ca rebuild`.

## How to get to it (user POV)

- The LaunchAgent's `ca pass` reads `.env` from the repo root. With no `.env`, or one lacking `VERCEL_TOKEN`, `VERCEL_TEAM_ID` or `VERCEL_PROJECT_ID`, it skips checkout and says what is missing.
- The page and the content creation repo read `checkout_visits`.

## Driving it with the ca CLI

Preconditions: Launch and Doctor from `SKILL.md` passed; `$DATA` holds only `.gitignore`. No seed sheet is needed.

- **First pass.** Run `CA_NOW="2026-11-27 09:00" "$RUN/ca" pass --checkout-fake testdata/checkout/vercel --no-push --data "$DATA"`. Stdout has `checkout: listed 0 Posts; 0 Check-ins due; 5 Raw reads; 1 archived responses`. `sqlite3 -readonly "$DATA/store.sqlite" "SELECT span, from_day, through_day, status, quote(visitors), quote(pageviews), quote(basis), quote(days_missing), quote(goal_visitors) FROM checkout_visits ORDER BY span, from_day"` gives November 23 to 26 as `read` (`31|40`, `22|27`, `0|0`, `18|21`), then `since|2026-11-23|2026-11-27|read|83|103|'vercel_count'|'[]'|1000`. `git -C "$DATA" log --stat -1` holds `raw/checkout/2026-11-27/090000-visits.json` and `store.sql`.
- **Only what it lacks.** Run `CA_NOW="2026-11-28 09:00"` with the same flags. Stdout has `2 Raw reads`, and `grep -o '"span":"[a-z]*","endpoint":"[a-z]*","since":"[^"]*"' "$DATA"/raw/checkout/2026-11-28/*-visits.json` lists only aggregate `2026-11-27` and count `since`.
- **Short pass.** `CA_NOW="2026-11-28 12:00"` with the same flags prints `the Daily pass already ran on 2026-11-28 ...; nothing skipped to retry ...`.
- **Older days from count.** On a fresh `$DATA`, run the first pass, then `CA_NOW="2026-12-27 09:00"` with the same flags. Stdout has `31 Raw reads`. November 27 is read from `count` (`read|12`). November 28's count is refused, so its row is `not_read` with reason `Vercel answered 402 payment_required: Upgrade to query this range`. The since row is `vercel_count|[]|2026-12-27|104|128`.
- **Rebuild.** `"$RUN/ca" rebuild --force --no-push --data "$DATA"` with the same `CA_NOW`, then the since row query, gives the same row.
- **Refused key.** On a fresh `DATA2=$(mktemp -d)`, run with `testdata/checkout/rejected`. Stdout has `checkout: skipped: Vercel refused the VERCEL_TOKEN in .env (403 forbidden: Not authorized); never read`, and `$DATA2/raw` does not exist. A later pass the same day retries it.
- **Busy.** With `testdata/checkout/busy`, the line is `checkout: skipped: Vercel answered 503 internal_server_error: Try again later for 2026-11-23 visits; the next slot retries; never read`.
- **Missing key.** With `testdata/checkout/no-key`, the line is `checkout: skipped: no VERCEL_TOKEN in .env; never read`.
- **No key anywhere.** `grep -rl made-up-key "$DATA" "$RUN/evidence"` finds nothing.

## Gotchas

- **First real read:** check whether Vercel snaps days to UTC. Compare `checkout_reads.vercel_since` with `since_at`. A Pacific day starts at `08:00:00Z`, or `07:00:00Z` in daylight time. If Vercel echoes `T00:00:00.000Z`, its day windows are UTC days, the day rows are shifted, and the windows must change.
- The fixtures are dated November and December 2026; set `CA_NOW` on every command.
- The made-up Vercel sums the fixture days a window covers. It answers an aggregate window that covers none of them with no rows.
- The Raw reads count includes a refused day's row.
- Without `--checkout-fake` the verification build has no checkout collector, so the other recipes are unchanged.

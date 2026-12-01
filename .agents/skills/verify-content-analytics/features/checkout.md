# Checkout visits

`ca pass` asks Vercel Web Analytics for the checkout page's visitors and page views: one query per whole Pacific day since 2026-11-23 that has no read yet and starts within a month of now, and one for the range from 2026-11-23 to now while it is within that month. Each pass's responses are archived as one file under `raw/checkout/<day>/`, inserted into `checkout_reads`, and worked out into `checkout_visits`: one row per day (a day never read stays `not_read`, never 0) and one `since` row counted against 1,000 visitors. Counts include Darrell's own and QA visits. The verification build never reads `.env`; `--checkout-fake DIR` points the real collector at a made-up Vercel over a fixture in `testdata/checkout/`.

## Sub-features

- `checkout-days` asks only for whole days it has no read of, still within a month's reach; a day Vercel has no rows for stays missing and is asked again next pass.
- `checkout-range` asks for the range since November 23 every full pass while it is within reach; `checkout_visits`' since row uses it (`vercel_range`).
- `checkout-sum` sums the read days once the range is out of reach (`sum_of_days`) and lists the days it lacks in `days_missing`.
- `checkout-skip` skips checkout with its reason in the run record for a missing or refused key, archives nothing, and never prints the key.
- `checkout-rebuild` gives the same `checkout_visits` from `ca rebuild`.

## How to get to it (user POV)

- The LaunchAgent's `ca pass` reads `.env` from the repo root. With no `.env` the pass has no checkout collector; with one lacking `VERCEL_TOKEN`, `VERCEL_TEAM_ID` or `VERCEL_PROJECT_ID` it skips checkout and says which.
- The page and the content creation repo read `checkout_visits`.

## Driving it with the ca CLI

Preconditions: Launch and Doctor from `SKILL.md` passed; `$DATA` holds only `.gitignore`. No seed sheet is needed.

- **First pass.** Run `CA_NOW="2026-11-27 09:00" "$RUN/ca" pass --checkout-fake testdata/checkout/vercel --no-push --data "$DATA"`. Stdout has `checkout: listed 0 Posts; 0 Check-ins due; 4 Raw reads; 1 archived responses`. `sqlite3 -readonly "$DATA/store.sqlite" "SELECT span, from_day, through_day, status, quote(visitors), quote(pageviews), quote(basis), quote(days_missing), quote(goal_visitors) FROM checkout_visits ORDER BY span, from_day"` gives days 23, 24 and 26 `read` (`31|40`, `22|27`, `18|21`), `2026-11-25|not_read|NULL|NULL`, and `since|2026-11-23|2026-11-27|read|83|103|'vercel_range'|'[]'|1000`. `git -C "$DATA" log --stat -1` holds `raw/checkout/2026-11-27/090000-visits.json` and `store.sql`.
- **Only what it lacks.** Run `CA_NOW="2026-11-28 09:00" "$RUN/ca" pass --checkout-fake testdata/checkout/vercel --no-push --data "$DATA"`. Stdout has `2 Raw reads`. `grep -o '"span":"[a-z]*","since":"[^"]*"' "$DATA"/raw/checkout/2026-11-28/*-visits.json` lists only `2026-11-25`, `2026-11-27` and the `since` range; the since row is `2026-11-28|read|92|'vercel_range'`.
- **Short pass.** `CA_NOW="2026-11-28 12:00"` with the same flags prints `the Daily pass already ran on 2026-11-28 ...; nothing skipped to retry ...`: checkout is read once a day.
- **Out of reach.** Run `CA_NOW="2026-12-26 09:00"` with the same flags. Stdout has `3 Raw reads` (November 28, December 24 and 25). The since row is `2026-12-25|read|104|128|'sum_of_days'` with `days_missing` starting `["2026-11-25","2026-11-29",...` and ending `"2026-12-23"]`; November 25 is never asked again.
- **Rebuild.** `CA_NOW="2026-12-26 09:00" "$RUN/ca" rebuild --force --no-push --data "$DATA"`, then the since row query, gives the same row.
- **Refused key.** On a fresh `DATA2=$(mktemp -d)`, run `CA_NOW="2026-11-27 09:00" "$RUN/ca" pass --checkout-fake testdata/checkout/rejected --no-push --data "$DATA2"`. Stdout has `checkout: skipped: Vercel refused the VERCEL_TOKEN in .env (403 forbidden: Not authorized); never read`; `run_records` has `full|checkout|skipped|Vercel refused ...`; `$DATA2/raw` does not exist. A later pass the same day retries it (`checkout (retry): skipped: ...`).
- **Missing key.** With `testdata/checkout/no-key` the line is `checkout: skipped: no VERCEL_TOKEN in .env; never read`.
- **No key anywhere.** `grep -rl made-up-key "$DATA" "$RUN/evidence"` finds nothing.

## Gotchas

- The fixtures are dated November and December 2026; set `CA_NOW` on every command.
- The made-up Vercel sums the fixture days a window covers, so the range ignores a missing day; real Vercel counts every visit.
- `--checkout-fake` and `--fake` can run in the same pass; they are different sources.
- Without `--checkout-fake` the verification build has no checkout collector, so the other recipes are unchanged.

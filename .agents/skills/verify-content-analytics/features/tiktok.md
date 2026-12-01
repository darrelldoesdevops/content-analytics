# TikTok Studio

`ca pass` reads TikTok Studio through the logged-in Chrome profile: source `tiktok` lists the account's Posts and keeps each due Post's insight JSON; source `tiktokexport` downloads the Studio ZIP at most once every 7 days for account totals, net follows and LIVE days. A missing or expired session cookie, a redirect to the login page, or a logged-out API answer skips with `log in to TikTok again`. In the verification build, `--tiktok-fake DIR` serves a made-up Studio over a fixture folder on a local port and reaches it with a made-up cookie and token header; no Chrome starts and TikTok is never visited.

## Sub-features

- `tiktok-list` lists every Post Studio shows, page by page (`cursor`, `has_more`), skipping Posts in review or with a `post_time` after the read (each skip, and each list page that came back empty, is a line in `run_records.notes`); after a page with `has_more`, it requests the next with `cursor=<cursor>`, then `cursor=<items so far>`, then `offset=<items so far>`, keeping the first that returns items; links are `https://www.tiktok.com/@<TIKTOK_HANDLE>/video/<item_id>` and the publish time is `post_time` (else `create_time`). Each unknown Post becomes its own Piece outside any Batch.
- `tiktok-insight` reads only due Posts: views, likes, comments, shares, saves, average watch, completion, new followers, 3-second hold (per-second retention at second 3), For You and search share. A field absent from the insight JSON stays missing.
- `tiktok-24h` derives 24h views from the hourly views: the hours from publishing through the hour holding the 24-hour mark, as of that hour's end (`kind = 'daily'`).
- `tiktok-zip` downloads the Studio ZIP at most once per 7 days into `account_totals` (`studio_export`), LIVE days as `live_*` metrics; a ZIP dropped by hand into `raw/tiktokexport/<YYYY-MM-DD>/` counts the same.
- `tiktok-login` skips with the reason in `run_records` and `daily_pass_sources`.
- `tiktok-secrets` keeps cookie values and auth headers out of every Raw read, the store and the output.

## How to get to it (user POV)

- Once: put `TIKTOK_HANDLE` (the handle in every Post link) in `.env`, then `ca login tiktok` opens Chrome on `.chrome-profile/` beside `data/`; Darrell logs in. From then on the LaunchAgent's `ca pass` includes TikTok. Never run `ca login` while verifying.
- When the page says `log in to TikTok again`, Darrell runs `ca login tiktok` again.

## Driving it with the ca CLI

Preconditions: Launch and Doctor from `SKILL.md` passed; `$DATA` holds only `.gitignore`; no sheet is needed.

- **First pass.** `CA_NOW="2026-01-13 18:00" "$RUN/ca" pass --tiktok-fake testdata/tiktok/studio --no-push --data "$DATA"`. Exit 0; stdout has `tiktok: listed 35 Posts, 35 new (...); 3 Check-ins due; 5 Raw reads; 2 archived responses; 3 notes in run_records: cursor=1 gave no items (1), not published yet (post_time after this read) (1), in review (1)` and `tiktokexport: listed 0 Posts; 0 Check-ins due; 0 Raw reads; 1 archived responses`.
- **Numbers.** `sqlite3 -readonly "$DATA/store.sqlite" "SELECT post_id, metric, quote(value) FROM observations WHERE check_in = '7d' AND post_id LIKE 'tiktok745%2-tiktok' AND metric IN ('saves','for_you_percent','search_percent')"` gives `saves|NULL`, `for_you_percent|92`, `search_percent|NULL`: absent fields stay NULL. Post `...1` has `three_second_hold_percent|62`, `completion_percent|21.4`, `search_percent|6`.
- **24h views.** `SELECT post_id, value, as_of FROM numbers WHERE kind = 'daily'` gives `...1|3800|2026-01-07T02:00:00Z` and `...3|996|2026-01-14T01:00:00Z`.
- **ZIP.** `SELECT metric, value FROM account_totals WHERE from_day = '2026-01-10'` includes `views|2700`, `net_follows|7`, `live_views|640`, `live_average_watch_duration|72`; no `live_*` row on a day of zeros. `run_records` for `2026-01-13` lists `raw/tiktokexport/2026-01-13/180000-studio.zip`.
- **Weekly.** The same command with `CA_NOW="2026-01-19 18:00"` archives no ZIP; with `"2026-01-20 18:00"` it archives one.
- **Logged out.** `--tiktok-fake testdata/tiktok/logged-out` gives `tiktok: skipped: log in to TikTok again (Studio sent the browser to its login page)`; `testdata/tiktok/expired` gives `(the session cookie expired on 2026-01-10)` for both sources.
- **No secrets.** `grep -r -e made-up-session-value -e made-up-token-header -e X-Tt-Token "$DATA"` finds nothing.

## Gotchas

- The insight JSON, list and ZIP shapes are made up; real field names are still to be checked against one real response. Ids, times and counts parse as a number or a numeric string; anything else stays missing.
- A response that does not parse is kept as it arrived under `$DATA/_damaged/raw/<source>/<day>/` (never `raw/`, which the rebuild reads), and the run record names that path.
- `tiktokexport` reports `read` on days the ZIP is not due, so its `last_read_on` is the last day it was checked.
- The real `Download` is not automated yet: on Darrell's Mac the export source skips with `drop a ZIP downloaded by hand into data/raw/tiktokexport/<day>/`.
- `--tiktok-fake` and a `.chrome-profile/` beside `$DATA` together would add two `tiktok` sources and the pass refuses; scratch data has no profile beside it.

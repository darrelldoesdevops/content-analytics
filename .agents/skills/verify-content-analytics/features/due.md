# Browser reads due

`ca due --browser` lists, read-only, each Check-in due now whose numbers only a signed-in browser shows: every TikTok number, and the Instagram numbers the API collector does not keep (profile visits, follows, average watch time). Each item has its link, publish time, the numbers wanted, its limit and the `ca read` command to fill in. The `read-browser-numbers` skill works through the list in Chrome; never drive that skill here.

## Sub-features

- `due-list` prints the due items most urgent first, with the TikTok Studio analytics link built from the Post's video id.
- `due-json` gives the same as JSON with `--json`; an empty list is `[]`.
- `due-per-number` lists an item while any of its browser-only numbers is unread, asking only for those; an API read never removes it. Never lists one not yet due.
- `due-late` keeps an item past its limit listed until the end of its late window (as long again as its Span), headed `, late, Nh past limit`, with an `until` line; `--json` adds `late` and `late_until`. A late read typed then counts, marked late.

## How to get to it (user POV)

- Darrell, or a Claude in Chrome session, runs `ca due --browser` from the repo root before the browser reads.

## Driving it with the ca CLI

Preconditions:

- Seed with `CA_NOW="2026-01-13 09:00" "$RUN/ca" import-sheet testdata/due-sheet.csv --batch d01 --no-push --data "$DATA"`.

- **List.** `CA_NOW="2026-01-13 09:00" "$RUN/ca" due --browser --data "$DATA"` says `4 browser reads due`: `d01-D5 tiktok 24h` (views, `--published-at TIME` because only planned), `d01-D2 tiktok 7d` (no `--views`: views is read), `d01-D1 tiktok 7d` (`open https://www.tiktok.com/tiktokstudio/analytics/7000000000000000001`), `d01-D1 instagram 7d` (profile_visits_attributed, follows_attributed, average_watch_seconds). D3 (past limit) and D4 (not due) are absent.
- **JSON.** Add `--json`; four objects with `piece`, `check_in`, `link`, `limit`, `numbers`, `command`.
- **Read-only.** `shasum "$DATA/store.sqlite" "$DATA/store.sql"` is the same before and after.
- **Recorded.** `CA_NOW="2026-01-13 09:00" "$RUN/ca" read d01-D5 tiktok --views 700 --published-at "2026-01-11 17:05" --no-push --data "$DATA"`, then list again: `3 browser reads due`, no D5.
- **Late.** On a fresh seed, `CA_NOW="2026-01-15 09:00" "$RUN/ca" due --browser --data "$DATA"` says `4 browser reads due`, each `late, 16h past limit`, D4 24h first (its late window ends Jan 15 17:00). `CA_NOW="2026-01-15 09:00" "$RUN/ca" read d01-D1 tiktok --views 5000 --no-push --data "$DATA"` prints `late, 16h past limit` beside the 7d views, and D1 tiktok leaves the list. At `2026-01-16 17:04` nothing is listed.

## Gotchas

- Fixtures are January 2026: without `CA_NOW` nothing is due.
- A Post with no link is never listed.

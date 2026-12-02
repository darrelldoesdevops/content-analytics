# Browser reads due

`ca due --browser` lists, read-only, each Check-in due now whose numbers only a signed-in browser shows: every TikTok number, and the Instagram numbers the API collector does not keep (follows, average watch time). Each item has its link, publish time, the numbers wanted, its limit and the `ca read` command to fill in. The `read-browser-numbers` skill works through the list in Chrome; never drive that skill here.

## Sub-features

- `due-list` prints the due items most urgent first, with the TikTok Studio analytics link built from the Post's video id.
- `due-json` gives the same as JSON with `--json`; an empty list is `[]`.
- `due-gone` drops an item once any of its browser numbers is read, and never lists one past its limit or not yet due.

## How to get to it (user POV)

- Darrell, or a Claude in Chrome session, runs `ca due --browser` from the repo root before the browser reads.

## Driving it with the ca CLI

Preconditions:

- Seed with `CA_NOW="2026-01-13 09:00" "$RUN/ca" import-sheet testdata/due-sheet.csv --batch d01 --no-push --data "$DATA"`.

- **List.** `CA_NOW="2026-01-13 09:00" "$RUN/ca" due --browser --data "$DATA"` says `3 browser reads due`: `d01-D5 tiktok 24h` (views, `--published-at TIME` because only planned), `d01-D1 tiktok 7d` (`open https://www.tiktok.com/tiktokstudio/analytics/7000000000000000001`), `d01-D1 instagram 7d` (follows_attributed, average_watch_seconds). D2 (read), D3 (past limit) and D4 (not due) are absent.
- **JSON.** Add `--json`; three objects with `piece`, `check_in`, `link`, `limit`, `numbers`, `command`.
- **Read-only.** `shasum "$DATA/store.sqlite" "$DATA/store.sql"` is the same before and after.
- **Recorded.** `CA_NOW="2026-01-13 09:00" "$RUN/ca" read d01-D5 tiktok --views 700 --published-at "2026-01-11 17:05" --no-push --data "$DATA"`, then list again: `2 browser reads due`, no D5.

## Gotchas

- Fixtures are January 2026: without `CA_NOW` nothing is due.
- A Post with no link is never listed.

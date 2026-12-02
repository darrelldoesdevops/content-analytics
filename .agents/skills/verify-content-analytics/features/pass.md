# Daily pass

`ca pass` runs the Daily pass: the first pass of a Pacific day is the full pass (each collector lists its Posts, only the due Check-ins are read, a run record says what was read or skipped and why, the store is rebuilt, and `data/` is committed and pushed). Later passes that day are short: they retry skipped sources and read only Check-ins that became due since the full pass or would close before 9:00 tomorrow, and with nothing to do they write nothing. The real collectors so far are checkout ([checkout.md](checkout.md)), YouTube ([youtube.md](youtube.md)) and Instagram, which runs only with a token file ([instagram.md](instagram.md)); `--fake DIR` adds the made-up one.

## Sub-features

- `pass-due` reads only Posts with a link whose Check-in has passed its age, is inside its limit, and is not served by a collector read; a hand-typed read that lacks numbers leaves them due.
- `pass-new-post` attaches a listed Post with a known link to that Post, then one with no known link to the one unlinked Piece on its Platform planned within 15 minutes of its publish time, and makes any other Post its own Piece outside any Batch, with a `note:` line saying why ([link.md](link.md)).
- `pass-record` inserts one `run_records` row per attempt (listed, new Posts, due Check-ins, Raw reads inserted, archived responses) and the day's `daily_passes` row.
- `pass-short` makes a later pass the same day retry skipped sources and read only Check-ins newly due since the full pass or closing before 9:00 tomorrow, printing only what it did and writing nothing when there is nothing to do.
- `pass-catch-up` records and commits archived responses an earlier run left uncommitted, dumps and commits the store, and pushes a data repo that is ahead of its remote, before anything else.
- `pass-skip` records a skipped source with its reason, last read day and days unread, in the run record and in `daily_pass_sources`.
- `pass-totals` loads each collector's account totals into `account_totals`.
- `pass-commit` commits what the pass wrote; `--no-push` only commits, and the default also pushes.

## How to get to it (user POV)

- The LaunchAgent runs `ca pass --data <repo>/data` at login and at five slots a day (`launchd/install.sh`; never install it while verifying).
- Darrell runs `ca pass` by hand in a terminal.

## Driving it with the ca CLI

Preconditions:

- Launch and Doctor from `SKILL.md` passed; `$DATA` holds only `.gitignore`.
- Seeded: `CA_NOW="2026-01-05 09:00" "$RUN/ca" import-sheet testdata/t01-sheet.csv --batch t01 --no-push --data "$DATA"`.

- **First pass.** Run `CA_NOW="2026-01-13 18:00" "$RUN/ca" pass --fake testdata/pass/fake --no-push --data "$DATA"`. Exit 0 and stdout has `fake: listed 6 Posts, 2 new (instagramigc1-instagram, youtubeytb1-youtube); 5 Check-ins due; 5 Raw reads; 2 archived responses`, `recorded the run in run_records for 2026-01-13`, `recomputed the store: 8 posts` and `committed "pass 2026-01-13" ... not pushed`.
- **Due only.** Run `sqlite3 -readonly "$DATA/store.sqlite" "SELECT post_id, value FROM numbers WHERE raw_path LIKE 'raw/fake/%' AND metric = 'views' ORDER BY post_id"`. Exactly `t01-A1-tiktok|9400`, `t01-A1-youtube|3100`, `t01-A2-tiktok|5200`, `t01-A2-youtube|2700`, `youtubeytb1-youtube|800`. `instagramigc1-instagram` (30 minutes old) is absent although the fixture has numbers for it. `t01-A1-tiktok` is read because the sheet's 7d read lacks numbers such as `accounts_reached`; its 7d views Observation stays the sheet's `9000`.
- **New Posts.** Run `sqlite3 -readonly "$DATA/store.sqlite" "SELECT id, quote(batch) FROM pieces WHERE batch IS NULL"`. `instagramigc1|NULL` and `youtubeytb1|NULL`. The fixture's `tiktok/a2/` (trailing slash, no `www.`) is `t01-A2-tiktok`, not a new Piece.
- **Run record.** Run `sqlite3 -readonly "$DATA/store.sqlite" "SELECT pass, source, status, reads, archived FROM run_records WHERE pass_date = '2026-01-13'"`. One row: `full|fake|read|5|` and the two archived responses under `raw/fake/2026-01-13/`.
- **Commit, not push.** Run `git -C "$DATA" log --stat -1` and `git -C "$RUN/remote.git" log -1 --format=%s main`. The data head is `pass 2026-01-13` holding `store.sql` and both archived responses; the remote head is still `import-sheet t01`.
- **Short pass, nothing to do.** Run `CA_NOW="2026-01-13 21:00" "$RUN/ca" pass --fake testdata/pass/fake --no-push --data "$DATA"`. Stdout is `the Daily pass already ran on 2026-01-13 (finished Tue Jan 13 18:00 PT); nothing skipped to retry and nothing newly due or closing before 9:00 tomorrow`; `git -C "$DATA" log -1 --format=%s` is unchanged.
- **Skipped source.** Run `CA_NOW="2026-01-16 09:00" "$RUN/ca" pass --fake testdata/pass/fake-expired --no-push --data "$DATA"`. Stdout has `fake: skipped: expired login; last read 2026-01-13, 3 day(s) unread`. Then `sqlite3 -readonly "$DATA/store.sqlite" "SELECT pass_date, status, reason, days_unread FROM daily_pass_sources ORDER BY pass_date"` gives `2026-01-13|read||0` and `2026-01-16|skipped|expired login|3`.
- **Short pass retries the skipped source.** Run `CA_NOW="2026-01-16 12:00" "$RUN/ca" pass --fake testdata/pass/fake --no-push --data "$DATA"` (the same source, now logged in). Stdout has `this short pass did:` then `fake (retry): listed 6 Posts; 0 Check-ins due; 0 Raw reads; 1 archived responses` and `committed "short pass 2026-01-16 12:00"`; `daily_pass_sources` for `2026-01-16` is now `read` with `0` days unread, and `run_records` for `2026-01-16` keeps both attempts: the 09:00 `full` one `skipped` with `expired login`, and the 12:00 `retry` one `read`.
- **Account totals.** Run `sqlite3 -readonly "$DATA/store.sqlite" "SELECT platform, metric, value, from_day, through_day FROM account_totals"`. `tiktok|followers|1200|2026-01-12|2026-01-12` and `youtube|net_follows|-2|2026-01-06|2026-01-12`.
- **Push.** On a fresh `$DATA`, seed, then run the first pass without `--no-push`. Stdout has `committed and pushed "pass 2026-01-13"` and `git -C "$RUN/remote.git" log -1 --format=%s main` is `pass 2026-01-13`.

## Gotchas

- Without `CA_NOW` the pass uses today's date, finds nothing due in the January 2026 fixtures, and still writes a run record for today. Delete `$DATA` and start again.
- A day with a run record only gets short passes. To drive a second full pass, use a later `CA_NOW` date or a fresh `$DATA`.
- `--fake` and `CA_NOW` exist only in the verification build. With a `ca` built without `-tags verify`, `--fake` is an unknown flag and `CA_NOW` is ignored.
- A second `ca` against the same `$DATA` while one runs is refused with `ca <command> (pid N) is writing`; run drives one at a time.
- `testdata/pass/fake` and `testdata/pass/fake-expired` are both source `fake`, so one pass can only run one of them. A skipped and a read source in the same pass is covered by `go test ./internal/pass/`.
- Run from the repo root: `--fake` and the sheet path are relative.
- The sheet's Instagram Posts have no link, so they are never due: no collector can find a Post without one.

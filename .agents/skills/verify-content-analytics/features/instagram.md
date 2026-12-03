# Instagram collector

`ca pass` reads Instagram through the Instagram API with Unified Login (`graph.facebook.com`) once a token file sits in the credential folder (`.ig-token.json`, ignored by git there): `--credentials DIR`, by default the repo root beside `data/`. It finds the account with `/me/assigned_instagram_accounts`, lists the account's Reels from the last 35 days, reads insights for the due ones, and reads yesterday's account totals, then re-reads the day three days back once the 48-hour lag has passed. It only reads the token file and never rewrites it. The verification build's `--instagram-fake DIR` points it at a made-up API over a fixture folder; the token file is still read from the credential folder.

## Sub-features

- `instagram-list` lists Reels (`media_product_type` REELS; if Instagram refuses that field, VIDEO media with a `/reel/` link) with link and publish time; photos and Reels older than the 28-day limit are left out.
- `instagram-read` turns each due Reel's insights into Raw reads with source `api` and the time read. A real 0 is stored as 0; a value the response leaves out stays missing. Watch time and skip rate (`ig_reels_avg_watch_time`, `ig_reels_video_view_total_time`, `reels_skip_rate`) are requested and archived but not stored as numbers until their units are confirmed. A metric Instagram rejects with error 100 is dropped and retried without it; the archived call names it under `rejected` with Meta's message, and it stays missing.
- `instagram-totals` loads views, accounts reached, interactions and the `follows_and_unfollows` `follow_type` breakdown as returned (`follows_and_unfollows_follower`, `follows_and_unfollows_non_follower`) per whole Pacific day into `account_totals`.
- `instagram-token` reads `.ig-token.json` without writing it and never puts the token in a Raw read, the store or the run record.
- `instagram-login-again` skips Instagram with `log in to Instagram again` when Instagram refuses the token (190) or ends the session (102), its `expires_at` has passed, or it covers other than one Instagram account. Permission errors (10, 200-299) skip with `check the app's permissions`, rate limits (4, 17, 32, 613) with `Instagram rate limit; the next slot retries`. Every reason names the failing call's path and fields or metrics, never the token.
- `instagram-no-token` adds no Instagram collector when the token file is missing.

## How to get to it (user POV)

- Darrell generates a token once in the App Dashboard (Unified Login configuration set to never expire) and saves it as `.ig-token.json` at the repo root; the LaunchAgent's `ca pass` then reads Instagram every day.
- The run record and `daily_pass_sources` say `log in to Instagram again` when he must generate a new one.

## Driving it with the ca CLI

Preconditions:

- Launch and Doctor from `SKILL.md` passed; `$DATA` holds only `.gitignore`. No sheet is needed.
- A made-up token beside `$DATA` (`_work/` is ignored, so `ca` will read it): `printf '{"access_token": "made-up-ig-token-1"}\n' >"$RUN/.ig-token.json"`.

- **First pass.** Run `CA_NOW="2026-01-13 18:00" "$RUN/ca" pass --instagram-fake testdata/instagram/api --no-push --data "$DATA"`. Exit 0 and stdout has `instagram: listed 2 Posts, 2 new (instagram17900000000000001-instagram, instagram17900000000000003-instagram); 2 Check-ins due; 2 Raw reads; 2 archived responses`.
- **Token untouched.** `cat "$RUN/.ig-token.json"` is still `{"access_token": "made-up-ig-token-1"}`.
- **Numbers.** `sqlite3 -readonly "$DATA/store.sqlite" "SELECT post_id, metric, value, source, read_at FROM numbers ORDER BY post_id, metric"`: seven rows for `instagram17900000000000001-instagram` (for example `reposts|3`, `views|5400`) and four for `instagram17900000000000003-instagram`, including `comments|0`, all `api` read at `2026-01-14T02:00:00Z`. No row is watch time or skip rate; `grep -c reels_skip_rate "$DATA"/raw/instagram/2026-01-13/*-read.json` is above 0.
- **Rejected metric.** `grep -B2 -A3 '"rejected"' "$DATA"/raw/instagram/2026-01-13/*-read.json` shows `"rejected": ["reposts"]`, status 400 and `does not support the reposts metric`; the next call's request has no `reposts`.
- **Missing stays missing.** `sqlite3 -readonly "$DATA/store.sqlite" "SELECT check_in, metric, status, quote(value) FROM observations WHERE post_id = 'instagram17900000000000003-instagram' AND metric IN ('reposts', 'saves')"`: every row is `not_yet_read|NULL`.
- **Account totals.** `sqlite3 -readonly "$DATA/store.sqlite" "SELECT metric, value, from_day FROM account_totals ORDER BY from_day, metric"`: `2026-01-10` has `accounts_reached`, `interactions` and `views` but no follow breakdown (its response is empty); `2026-01-12` adds `follows_and_unfollows_follower|12` and `follows_and_unfollows_non_follower|3`.
- **No token in data.** `grep -rl made-up-ig-token "$DATA"` prints nothing (exit 1); `grep -oh 'access_token=[A-Za-z0-9-]*' "$DATA"/raw/instagram/2026-01-13/*-list.json` prints only `access_token=REDACTED`.
- **No deprecated metric.** `grep -rhoE 'plays|impressions|video_views|clips_replays_count|ig_reels_aggregated_all_plays_count' "$DATA/raw/instagram"` prints nothing; each archived call keeps its request.
- **Log in again.** Run `CA_NOW="2026-01-16 09:00" "$RUN/ca" pass --instagram-fake testdata/instagram/api-expired --no-push --data "$DATA"`. Stdout has `instagram: skipped: log in to Instagram again: Instagram refused the token in .ig-token.json: GET /v27.0/me/assigned_instagram_accounts?fields=id,username: Error validating access token: Session has expired.; last read 2026-01-13, 3 day(s) unread`, and `daily_pass_sources` for `2026-01-16` is `skipped` with that reason.
- **No token file.** Move `$RUN/.ig-token.json` aside and run `CA_NOW="2026-01-17 09:00" "$RUN/ca" pass --instagram-fake testdata/instagram/api --no-push --data "$DATA"`: stdout has `no collectors yet` and no `instagram` line.
- **Credential folder.** Move the token that was set aside to `$RUN/creds/.ig-token.json` (still under ignored `_work/`) and run `CA_NOW="2026-01-18 09:00" "$RUN/ca" pass --instagram-fake testdata/instagram/api --credentials "$RUN/creds" --no-push --data "$DATA"`. Stdout has `instagram: listed 2 Posts; 0 Check-ins due; 0 Raw reads; 1 archived responses`, and `ls -A "$RUN"` has no `.ig-token.json`.

## Gotchas

- Without `--credentials`, the token file is read from the folder that holds `$DATA`, so it is `$RUN/.ig-token.json`, never the repo root's. Put only made-up tokens there.
- `ca` refuses a token file git does not ignore; outside `_work/` the skip says `not ignored by git`.
- The made-up API runs inside `ca` for one command and accepts only the tokens in the fixture's `tokens.json`.
- `--instagram-fake` exists only in the verification build.
- Fixture dates are January 2026; always set `CA_NOW`.

# YouTube collector

`ca pass` reads YouTube by API when a `client_secret*.json` sits in the credential folder (`--credentials DIR`, by default the folder holding `data/`): it refreshes the access token from `.yt-token.json` there and writes the new one back there, lists the uploads with each Post's type (short, long_form or live), polls views, likes and comments for due 7d and 28d Check-ins, keeps daily history totals (24h views, and the 7d and 28d sums and averages) once every day through the Check-in's day has arrived, and reads the account's daily views, watch minutes and net subscribers. The verification build's `--youtube DIR` runs that same collector, signed in with made-up credentials in a temp folder, against a made-up Google serving `DIR` as of `CA_NOW`, with Analytics rows arriving 3 days late.

## Sub-features

- `youtube-list` lists the uploads (an upload that is not public is left out) as new Posts with their link, publish time and `post_type`.
- `youtube-poll` reads views, likes and comments for Posts with a due 7d or 28d Check-in; a hidden like count stays missing.
- `youtube-daily` keeps a Check-in's daily total only once every day from the publish day through the Check-in's day has arrived; a later pass fills it in. A day has arrived once the same pass's account report has it; a video's day with no row then counts as 0 (Analytics leaves out zero-view days), and a day past the account report stays missing, never 0.
- `youtube-account` loads one-day `views`, `watch_minutes` and `net_follows` rows into `account_totals`.
- `youtube-skip` skips YouTube with `log in to YouTube again` when Google refuses the refresh token.
- `youtube-credentials` reads `client_secret*.json` and `.yt-token.json` from the `--credentials` folder, never from beside `--data`; a `--credentials` that is not a folder stops the pass before it writes.

## How to get to it (user POV)

- Darrell copies `client_secret*.json` and `.yt-token.json` from the content creation repo to this repo's root, then the LaunchAgent or a hand-run `ca pass` reads YouTube.
- A real read-only run uses `ca pass --credentials <repo root> --no-push --data <scratch folder>`: the refreshed token goes back to the repo root, so no token lands in scratch.
- When the token is revoked, the pass prints `youtube: skipped: log in to YouTube again` and Darrell signs in again.

## Driving it with the ca CLI

Preconditions: Launch and Doctor from `SKILL.md` passed; `$DATA` holds only `.gitignore`. No sheet is needed.

- **First pass.** Run `CA_NOW="2026-01-13 18:00" "$RUN/ca" pass --youtube testdata/pass/youtube --no-push --data "$DATA"`. Exit 0 and stdout has `youtube: listed 4 Posts, 4 new (youtubeLive0000003-youtube, youtubeLong0000002-youtube, youtubeShrt0000001-youtube, youtubeShrt0000004-youtube); 3 Check-ins due; 5 Raw reads; 2 archived responses`.
- **Types.** Run `sqlite3 -readonly "$DATA/store.sqlite" "SELECT id, post_type FROM posts ORDER BY id"`. `youtubeLive0000003-youtube|live`, `youtubeLong0000002-youtube|long_form`, `youtubeShrt0000001-youtube|short`, `youtubeShrt0000004-youtube|short`.
- **Poll and 24h history.** Run `sqlite3 -readonly "$DATA/store.sqlite" "SELECT check_in, metric, value, kind, as_of FROM observations WHERE post_id = 'youtubeShrt0000001-youtube' AND metric IN ('views', 'likes', 'engaged_views') AND check_in <> '28d' ORDER BY 1, 2"`. `24h|views|1540|daily|2026-01-07T08:00:00Z`, `7d|engaged_views|||` (not arrived yet), `7d|likes|96|poll|2026-01-14T02:00:00Z`, `7d|views|3150|poll|2026-01-14T02:00:00Z`.
- **Account totals.** Run `sqlite3 -readonly "$DATA/store.sqlite" "SELECT metric, value FROM account_totals WHERE from_day = '2026-01-10' ORDER BY metric"`. `net_follows|4`, `views|1981`, `watch_minutes|2633`. Nothing after `2026-01-10`: later days have not arrived.
- **Fill in later.** Run `CA_NOW="2026-01-20 09:00" "$RUN/ca" pass --youtube testdata/pass/youtube --no-push --data "$DATA"`. Stdout has `youtube: listed 4 Posts; 1 Check-ins due; 8 Raw reads; 2 archived responses`. The observations query above now gives `7d|engaged_views|2280|daily|2026-01-13T08:00:00Z`, and `7d|views|2850|daily|2026-01-13T08:00:00Z` (the daily total stands at 7d 7h, before the poll at 8d 1h, so it becomes the Observation).
- **Missing day.** Run `sqlite3 -readonly "$DATA/store.sqlite" "SELECT post_id, metric, status, quote(value) FROM observations WHERE check_in = '7d' AND metric IN ('views', 'engaged_views') AND post_id IN ('youtubeLong0000002-youtube', 'youtubeShrt0000004-youtube') ORDER BY 1, 2"`. `youtubeLong0000002-youtube|engaged_views|read|592` (its history lacks 2026-01-09, which the account report has, so that day counts as 0), `youtubeLong0000002-youtube|views|read|830` from the poll, `youtubeShrt0000004-youtube|engaged_views|not_yet_read|NULL` (its 7d day, 2026-01-19, is past the account report's 2026-01-17) and `youtubeShrt0000004-youtube|views|read|3420`.
- **Baselines by type.** In a fresh `$DATA`, run `CA_NOW="2026-01-10 09:00" "$RUN/ca" pass --youtube testdata/pass/youtube-types --no-push --data "$DATA"` (five live Posts, then a Short, an untyped Post and a sixth live Post). `"$RUN/ca" show youtubeShrt0000006-youtube --data "$DATA"` has `7d  views  3000  —  short  no baseline yet` (the live Posts are not Shorts); `youtubeLive0000008-youtube` has `900  300 (5 posts)  live  3.0×`; `youtubeUnkn0000007-youtube` has `600  350 (6 posts)  type unknown  1.7×` (every earlier Post, as before types). `multiples.baseline_type` is `short`, `live` and NULL.
- **No token in the archive.** Run `grep -rlE 'Bearer|Authorization|made-up-(access|refresh|client-secret)' "$DATA"`. No output, exit 1.
- **Revoked token.** Run `CA_NOW="2026-01-21 09:00" "$RUN/ca" pass --youtube testdata/pass/youtube-revoked --no-push --data "$DATA"`. Stdout has `youtube: skipped: log in to YouTube again; last read 2026-01-20, 1 day(s) unread`, and `sqlite3 -readonly "$DATA/store.sqlite" "SELECT reason FROM run_records WHERE pass_date = '2026-01-21'"` is `log in to YouTube again`.
- **Credential folder.** In a fresh `$DATA`, write a made-up client with no token: `mkdir "$RUN/creds" && printf '{"installed":{"client_id":"made-up","client_secret":"made-up"}}\n' >"$RUN/creds/client_secret.json"`. Run `CA_NOW="2026-01-13 18:00" "$RUN/ca" pass --credentials "$RUN/creds" --no-push --data "$DATA"`. Stdout has `youtube: skipped: log in to YouTube again: .yt-token.json is missing; copy it from the content creation repo or sign in with its scripts/yt-auth.mjs; never read`. `ls -A "$RUN"` shows no `client_secret*.json` or `.yt-token.json`. In another fresh `$DATA`, the pass without `--credentials` has no `youtube` line.
- **No such folder.** Run `CA_NOW="2026-01-13 18:00" "$RUN/ca" pass --credentials "$RUN/missing" --no-push --data "$DATA"`. Exit 1 and stderr starts `ca: invalid value "$RUN/missing" for flag -credentials: not a folder`; `git -C "$DATA" log -1` has not moved.

## Gotchas

- `--youtube` and `--fake` are separate sources, so one pass can run both.
- The made-up Google answers as of `CA_NOW`: uploads published later are left out and Analytics rows stop 3 days before it. Without `CA_NOW` nothing in the January 2026 fixtures is in the 14-day window daily totals are read in.
- The made-up credentials go to a new `ca-verify-youtube-*` folder under the system temp folder on each run; they are not the real files and nothing reaches Google.
- Never put a real `client_secret*.json` beside `$DATA` or in a `--credentials` folder: the real collector would join the pass and call Google. For the same reason the credential-folder recipe has no `.yt-token.json` with a refresh token.
- `--youtube` always signs in from its own temp folder and ignores `--credentials`. The CLI recipe proves only where the files are read; `go test ./internal/youtube -run 'TestCollector/the_refreshed_token'` proves the refresh writes back only to the folder the collector was given.
- The made-up Google refuses any Analytics query that is not a documented channel report, as Google does. A refused report prints `youtube: the Analytics report dimensions=… metrics=… failed, so its numbers are not read this pass: …` on stderr and leaves only its own numbers unread. A `fake.json` holding `{"unsupported": ["creatorContentType"]}` in a copy of the fixture folder forces that.

# Serve

`ca serve` shows the decision page in a browser at `/` and answers its home screen, Piece screen and Batch read as JSON under `/api`, on `127.0.0.1` only, reading `store.sqlite` read-only (one read transaction per request, 5 s busy timeout). At start it applies any migrations the store lacks, so an older store works. Its one write is saving a Call: a `calls` row, then `store.sql` committed and pushed like any write (`--no-push` only commits). The page is HTML drawn on the server from the same answers, so it shows the same numbers. A missing number is `null` with a `<field>_missing` reason beside it (`not yet read`, `past limit`, `no baseline yet`, `no publish time`, `views is 0`, `not registered`, `type unknown`, `too few`), never `0`.

## Sub-features

- `serve-home` (`GET /api/home`): checkout pace (visitors since November 23 against 1,000, per day, Maria's `checkout views` Benchmark, each day), what is due now (Batch Check-ins whose last Post has passed the Check-in's age, with at least one Post read in its Span and no Call, and YouTube packaging reads while the Check-in's Span is open), the upcoming Batch Check-ins (including those whose Spans are open but have no read yet), `past_limit` (Batch Check-ins where no Post was read in its Span and every Span has closed), the latest Batch's Posts by Check-in status, the last 10 Pieces, and each source the last pass skipped with its reason and days unread.
- `serve-piece` (`GET /api/pieces/{piece}`): a Posts × Check-ins grid; each number with its Baseline, `baseline_type` (`short`, `long_form` or `live`; `null` with `type unknown` for an untyped Post) and Multiple or `no baseline yet`, its read time, the age it was actually read at, and `late` once read past halfway from the Check-in's age to its limit (a per-view number takes the later age of its two reads, and is late when either is). A Late read (typed after the limit, inside the late window) also has `past_limit_hours`, its whole hours past the limit, the more of its two reads' for a per-view number. Beside the grid: the Piece's Batch, its Labels (or `null`, `not registered`) and its packaging numbers.
- `serve-batch-read` (`GET /api/batches/{batch}/check-ins/{check_in}`, 7d or 28d): step 1, "which Posts worked?". Each Post's numbers lead with its Piece's Job's metrics (growth: views, follows per view; trust: saves, shares and comments per view, completion; sales: profile visits and comments per view), then every other metric with a read; each with its Multiple, `late` and the Benchmarks beside it. Also this Batch's median against the previous Batch's per Platform, Post type and metric (an unread previous median lists each Piece screen reason with its Post count, most first, a tie in the fixed reason order: `past limit (3), views is 0 (1)`; `no baseline yet` with no previous Posts). The previous Batch is the one whose earliest Post went out last before this one's; a tie goes by Batch name. Checkout visits cover the Batch's publish days (`null` with `no publish time` when no Post has one); with no day read, the reason is `not yet read`, or Vercel's own words when Vercel refused every day. `.../labels` is step 2, "which Labels keep working?": each Label value's Post count, how many have a Multiple, and the median Multiple per metric across all history; `too few` under 4, `no baseline yet` with no Multiple; `dimensions_skipped` for a Label with one value on every compared Piece that has one.
- `serve-call` (`POST .../calls`, `application/json` only): saves `{worked, did_not_work, to_repeat, moved_by, step1_digest, step2_digest}` with the numbers both steps showed: posts, medians, the previous Batch they compare with, checkout visits and label groups. Each step gives its own `numbers_digest`, a digest of everything it shows but `as_of` and the Calls listed. The page sends step 1's as `step1_digest` and step 2's as `step2_digest`, each from the screen Darrell saw. When either step's numbers changed since, the POST gets 409 naming the step and saves nothing. Only the clock moving within a Check-in keeps the digests, unless a number turns past limit. Home then gives `last_call` and drops the read from `due_now`; the Piece screen lists its Batch's `calls`.
- `serve-page` (`GET /`, `/batches/{batch}/check-ins/{check_in}` and `.../labels`, `/pieces/{piece}` and `.../drawer`, `/posts/{post}/packaging/{check_in}`): the decision page in the Postmortem look (#14). A status strip (Batch, Check-in, Posts read, opened, status), a timeline rail of the due reads, two steps each, then the upcoming ones, and Back and Next question through the due reads. Step 1 draws each Post's Multiple on a strip plot against a 1× line, with a metric chip per metric that has a read and the evidence table in a fold. Step 2 shows Label groups for the chosen metric and the Call form (what worked, what didn't, what to repeat, the number that moved you), which posts JSON to `.../calls` with both steps' digests. A past-limit Check-in shows in grey on Home and the rail, its status strip says `past limit`, and it offers no Call (the POST gets 409). One rule decides due, upcoming or past limit for Home, the rail, the status strip, the Call form and the save guard, so a Check-in with no read yet while Spans are open says upcoming everywhere and takes no Call. Dates carry the year when it is not the current year. Blue is above Baseline, yellow below, darker further from 1×; a hollow ring marks a missing number with its reason (a Post with no number at all takes its Check-in status: `past limit`, `no publish time` or `not yet read`); `*` marks a read past halfway through its Span; a Late read shows `late, Nh past limit` beside its Multiple or reason, and on the strip plot after ` · `. A counted Late read makes its Check-in due like any read. A past-limit Check-in whose late window is still open says a late read typed by hand can still count until the day it ends. A Piece link opens the Piece in a side drawer. The packaging read is a placeholder until #105. Light and dark follow the Mac's setting.
- `serve-local` listens on `127.0.0.1` only; `--port 0` picks a free port and the first line says which.

## How to get to it (user POV)

- Darrell runs `ca serve --data data` in a terminal and opens `http://127.0.0.1:8047/` in a browser; Ctrl-C stops it. The JSON is under `/api`, for example `http://127.0.0.1:8047/api/home`.

## Driving it with the ca CLI

Preconditions: Launch and Doctor from `SKILL.md` passed; `$DATA` holds only `.gitignore`. Seed it:

```bash
export CA_NOW="2026-04-20 09:00"
"$RUN/ca" import-sheet testdata/t01-sheet.csv --batch t01 --no-push --data "$DATA"
"$RUN/ca" register testdata/t01 --no-push --data "$DATA"
"$RUN/ca" import-sheet testdata/t02-sheet.csv --batch t02 --no-push --data "$DATA"
"$RUN/ca" import-sheet testdata/t03-sheet.csv --batch t03 --no-push --data "$DATA"
"$RUN/ca" read t03-Q1 youtube --views 300 --at "2026-03-22 07:00" --no-push --data "$DATA"
"$RUN/ca" read t03-Q1 youtube --thumbnail-impressions 5000 --thumbnail-ctr-percent 4.2 --at "2026-03-27 19:00" --no-push --data "$DATA"
CA_NOW="2026-11-27 09:00" "$RUN/ca" pass --checkout-fake testdata/checkout/vercel --no-push --data "$DATA"
CA_NOW="2026-11-28 09:00" "$RUN/ca" pass --checkout-fake testdata/checkout/expired --no-push --data "$DATA"
unset CA_NOW
```

Start it on a free port, with the clock on March 28 so t03's 7d Span is open:

```bash
CA_NOW="2026-03-28 09:00" "$RUN/ca" serve --port 0 --data "$DATA" >"$RUN/evidence/serve-log.txt" 2>&1 &
SERVE_PID=$!
until grep -q '^serving' "$RUN/evidence/serve-log.txt"; do sleep 0.2; done
URL=$(grep -o 'http://127.0.0.1:[0-9]*' "$RUN/evidence/serve-log.txt")
```

- **Loopback only.** `lsof -nP -a -p $SERVE_PID -iTCP -sTCP:LISTEN` shows `TCP 127.0.0.1:<port> (LISTEN)`. `curl -m 2 "http://$(ipconfig getifaddr en0):${URL##*:}/api/home"` fails with exit 7. A request naming another host (`curl -H "Host: rebound.example.com" "$URL/api/home"`) gets 421, which stops DNS rebinding. (`0.0.0.0` is not a test: macOS sends it to loopback.)
- **Home.** `curl -s "$URL/api/home" | jq -c '[.due_now[] | [.read, (.batch // .post), .check_in]]'` gives `[["batch","t01","7d"],["batch","t02","7d"],["packaging","t03-Q1-youtube","7d"]]`; `.past_limit` holds t01 28d. `.upcoming` starts with t03 7d at `2026-03-29T17:00:00-07:00`; `.latest_batch.check_ins[1].posts_by_status` is `{"partial":3,"upcoming":1}`; `.last_pieces[0].route` is `/api/pieces/t03-Q3`; `.sources_skipped[0]` is checkout with the Vercel refusal and `last_read_on` `2026-11-27`.
- **Pace.** `.checkout_pace` has `visitors` `83`, `goal_visitors` `1000`, `through_day` `2026-11-27`, and `by_day` November 27 is `"visitors": null, "visitors_missing": "not yet read"`. Restart with `CA_NOW="2026-11-28 12:00"` for `visitors_per_day` `18.97` over `days_counted` `4.38`.
- **Home to a Piece.** `curl -s "$URL$(curl -s "$URL/api/home" | jq -r '.last_pieces[2].route')"` is t03-Q1. In `.posts[]` for `t03-Q1-tiktok`, 7d `views` is `5100`, `baseline` `2550` (30 posts), `multiple` `2`; `likes` has `baseline` `0` and `"multiple": null, "multiple_missing": "no baseline yet"`; `saves` is `"value": null, "value_missing": "not yet read"`. `t03-Q1-youtube` 24h views is `300` at `age_read_hours` `38`, `late` `true`. `.packaging` holds t03-Q1-youtube 7d thumbnail impressions `5000` and click-through `4.2`. `.labels` is `null` with `not registered`; `/api/pieces/t01-A2` has `labels.job` `trust`.
- **Not found.** `curl -s -w '%{http_code}' "$URL/api/pieces/nope"` ends `404`.
- **Stop.** `kill -INT $SERVE_PID; wait $SERVE_PID; echo "exit=$?"` gives `exit=0`.

### Batch read and Call

Seed a fresh scratch clone (`scratch-data.sh`) with a Batch registered after a checkout read, then push it so the remote matches:

```bash
export CA_NOW="2026-04-20 09:00"
"$RUN/ca" import-sheet testdata/t02-sheet.csv --batch t02 --no-push --data "$DATA"
"$RUN/ca" import-sheet testdata/t03-sheet.csv --batch t03 --no-push --data "$DATA"
CA_NOW="2026-11-27 09:00" "$RUN/ca" pass --checkout-fake testdata/checkout/vercel --no-push --data "$DATA"
export CA_NOW="2026-12-05 09:00"
"$RUN/ca" import-sheet testdata/t05-sheet.csv --batch t05 --no-push --data "$DATA"
"$RUN/ca" register testdata/t05 --no-push --data "$DATA"
git -C "$DATA" push --quiet origin HEAD:main
```

Start `ca serve --port 0` as above (still `CA_NOW="2026-12-05 09:00"`), then `B="$URL/api/batches/t05/check-ins/7d"`:

- **Step 1.** `curl -s "$B" | jq -c '.posts[] | [.post, .job, ([.numbers[].metric] | .[:2])]'` shows R1 `growth` `["views","follows_per_view"]`, R2 `trust` `["saves_per_view","shares_per_view"]`, R5 tiktok `sales` `["profile_visits_per_view","comments_per_view"]`. `.previous_batch` is `t03`; the tiktok views median (`post_type` `null`, `type unknown`) is `2750` over 6 Posts against `3825` over 2; tiktok saves has `previous_missing` `past limit (3)`. `.checkout_visits` covers 2026-11-23 to 2026-11-25 with `visitors` `53`. R6 views and `follows_per_view` are `late` `true`.
- **Step 2.** `curl -s "$B/labels" | jq -c '[.groups[] | select(.dimension=="job" and .metric=="views")]'` gives growth 4 Posts at `1.32`, sales 2 Posts (R5 on TikTok and YouTube) and trust 1 Post, each with `"median_multiple": null, "median_multiple_missing": "too few"`. Growth `saves_per_view` counts 4 Posts, `multiples` `0`, `no baseline yet`. `.dimensions_skipped` is opening `as-is` and cta_delivery `spoken`.
- **Stale Call.** `D1=$(curl -s "$B" | jq -r .numbers_digest)`, then `"$RUN/ca" read t05-R5 youtube --saves 4 --at "2026-12-02 18:20" --data "$DATA"`, then `D2=$(curl -s "$B/labels" | jq -r .numbers_digest)`. The POST below with `$D1` and `$D2` answers 409 `the numbers changed on step 1 ...; reload it`, and `calls` stays empty.
- **Call.** Take `D1` and `D2` again, then `curl -s -X POST -H 'Content-Type: application/json' -d "{\"worked\":\"x\",\"moved_by\":\"follows_per_view\",\"step1_digest\":\"$D1\",\"step2_digest\":\"$D2\"}" "$B/calls"` answers 201 with `call.id` `1` and `backup` `committed and pushed "call t05 7d" ...`. `git -C "$RUN/remote.git" log -1 --format=%s main` is `call t05 7d`. `sqlite3 -readonly "$DATA/store.sqlite" 'SELECT json_array_length(posts_shown) FROM calls'` is `7`. Home's `.last_call.id` is `1` and `due_now` has no t05 7d. The same POST as `text/plain` gets 415.
- **Restore.** Stop serve, move `store.sqlite` aside, then `"$RUN/ca" restore --data "$DATA"`: the Call row comes back unchanged.

### The page

Seed a fresh scratch clone as in Batch read and Call, start `ca serve --port 0` with `CA_NOW="2026-12-05 09:00"`, and open `$URL/` in a browser (Claude in Chrome, or a headless Chrome for screenshots). Check light and dark: the page follows the Mac's setting, and a headless browser can emulate either.

- **Home.** The status strip says `5 due` and `Next Dec 23 · t05 28d`. The rail lists Home, then each due read twice (Posts, Labels), then t05 28d greyed. Checkout pace reads `83 of 1,000 visitors since 2026-11-23`. `curl -s -o /dev/null -w '%{http_code} %{content_type}' "$URL/"` gives `200 text/html; charset=utf-8`.
- **Step 1.** Next question walks to `/batches/t05/check-ins/7d`. The strip plot shows R1 TikTok in blue at `2.3×`, R4 in yellow at `0.6×`, R5 YouTube as a hollow ring with `no baseline yet`, and R6 at `0.9× *`. The `follows per view` chip redraws the plot and names Lana Kearney's ~2% Benchmark. The fold opens the evidence table.
- **Drawer.** Clicking R1 opens the Piece in a side drawer over the page: Labels as pills, a Posts × Check-ins grid, the Calls on its Batch. Escape closes it. `$URL/pieces/t05-R1` is the same Piece as a page.
- **Step 2 and Call.** Next question walks to `.../labels`: job growth `1.3×`, the small groups greyed with `too few`. Fill the three prompts, pick `views` as the number that moved you, and Save Call. The page reloads with the Call above the form and the status `called`; Home shows it under Last Call and no longer lists t05 7d. `git -C "$RUN/remote.git" log -1 --format=%s main` is `call t05 7d`.
- **Step 2 without step 1.** Open `$URL/batches/t05/check-ins/7d/labels` from the rail: no form, only a link back to step 1. Next question on step 1 carries step 1's digest (`?step1=...`), so a Call keeps the step 1 numbers Darrell saw; when they changed since, Save Call says `Not saved: the numbers changed on step 1 ...`.
- **Not due.** `$URL/batches/t05/check-ins/28d/labels` has no form: `This read is not due yet, so it takes no Call.`
- **Packaging.** With `CA_NOW="2026-03-28 09:00"` on the first seed, Home lists `Packaging · t03-Q1-youtube`; it opens a placeholder that links to the Piece.

## Gotchas

- `CA_NOW` is read once when `ca serve` starts; restart it to judge at another clock.
- What is due depends on the clock: the fixtures are dated January to March 2026 and the checkout fixtures November 2026, so no single clock shows everything.
- The packaging route a due read opens (`/api/posts/.../packaging/...`) is #105; until then the JSON is 404 and the page shows a placeholder.
- A Call for a read not yet due is refused with 409, and so is one whose `step1_digest` or `step2_digest` no longer matches. While another `ca` command holds the write lock, a Call gets 503; serve still starts unless the store needs a migration. A `store.sqlite` that no `ca` made (0 bytes, or built from `data/raw/` before migrations) stops serve at start with a `ca restore --force` or `ca rebuild` hint, and the file is left as it was. Each POST adds one Call; none is edited.
- Kill the server before Cleanup; it is the one thing a drive leaves running.

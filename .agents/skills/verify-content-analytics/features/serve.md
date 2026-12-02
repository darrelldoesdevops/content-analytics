# Serve

`ca serve` answers the decision page's home screen and Piece screen as JSON on `127.0.0.1` only, reading `store.sqlite` read-only (one read transaction per request, 5 s busy timeout) and never writing it. There is no HTML yet; the look is its own issue. A missing number is `null` with a `<field>_missing` reason beside it (`not yet read`, `past limit`, `no baseline yet`, `no publish time`, `views is 0`, `not registered`, `type unknown`), never `0`.

## Sub-features

- `serve-home` (`GET /api/home`): checkout pace (visitors since November 23 against 1,000, per day, Maria's `checkout views` Benchmark, each day), what is due now (Batch Check-ins whose last Post has passed the Check-in's age and that have no Call, and YouTube packaging reads while the Check-in window is open), the upcoming Batch Check-ins, the latest Batch's Posts by Check-in status, the last 10 Pieces, and each source the last pass skipped with its reason and days unread.
- `serve-piece` (`GET /api/pieces/{piece}`): a Posts × Check-ins grid; each number with its Baseline, `baseline_type` (`short`, `long_form` or `live`; `null` with `type unknown` for an untyped Post) and Multiple or `no baseline yet`, its read time, the age it was actually read at, and `late` once read past halfway from the Check-in's age to its limit. Beside the grid: the Piece's Batch, its Labels (or `null`, `not registered`) and its packaging numbers.
- `serve-local` listens on `127.0.0.1` only; `--port 0` picks a free port and the first line says which.

## How to get to it (user POV)

- Darrell runs `ca serve --data data` in a terminal and opens `http://127.0.0.1:8047/api/home`; Ctrl-C stops it.
- The page (a later issue) reads these routes.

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
CA_NOW="2026-11-28 09:00" "$RUN/ca" pass --checkout-fake testdata/checkout/rejected --no-push --data "$DATA"
unset CA_NOW
```

Start it on a free port, with the clock on March 28 so t03's 7d window is open:

```bash
CA_NOW="2026-03-28 09:00" "$RUN/ca" serve --port 0 --data "$DATA" >"$RUN/evidence/serve-log.txt" 2>&1 &
SERVE_PID=$!
until grep -q '^serving' "$RUN/evidence/serve-log.txt"; do sleep 0.2; done
URL=$(grep -o 'http://127.0.0.1:[0-9]*' "$RUN/evidence/serve-log.txt")
```

- **Loopback only.** `lsof -nP -a -p $SERVE_PID -iTCP -sTCP:LISTEN` shows `TCP 127.0.0.1:<port> (LISTEN)`. `curl -m 2 "http://$(ipconfig getifaddr en0):${URL##*:}/api/home"` fails with exit 7. A request naming another host (`curl -H "Host: rebound.example.com" "$URL/api/home"`) gets 421, which stops DNS rebinding. (`0.0.0.0` is not a test: macOS sends it to loopback.)
- **Home.** `curl -s "$URL/api/home" | jq -c '[.due_now[] | [.read, (.batch // .post), .check_in]]'` gives `[["batch","t01","7d"],["batch","t01","28d"],["batch","t02","7d"],["packaging","t03-Q1-youtube","7d"]]`. `.upcoming` starts with t03 7d at `2026-03-29T17:00:00-07:00`; `.latest_batch.check_ins[1].posts_by_status` is `{"partial":3,"upcoming":1}`; `.last_pieces[0].route` is `/api/pieces/t03-Q3`; `.sources_skipped[0]` is checkout with the Vercel refusal and `last_read_on` `2026-11-27`.
- **Pace.** `.checkout_pace` has `visitors` `83`, `goal_visitors` `1000`, `through_day` `2026-11-27`, and `by_day` November 27 is `"visitors": null, "visitors_missing": "not yet read"`. Restart with `CA_NOW="2026-11-28 12:00"` for `visitors_per_day` `18.97` over `days_counted` `4.38`.
- **Home to a Piece.** `curl -s "$URL$(curl -s "$URL/api/home" | jq -r '.last_pieces[2].route')"` is t03-Q1. In `.posts[]` for `t03-Q1-tiktok`, 7d `views` is `5100`, `baseline` `2550` (30 posts), `multiple` `2`; `likes` has `baseline` `0` and `"multiple": null, "multiple_missing": "no baseline yet"`; `saves` is `"value": null, "value_missing": "not yet read"`. `t03-Q1-youtube` 24h views is `300` at `age_read_hours` `38`, `late` `true`. `.packaging` holds t03-Q1-youtube 7d thumbnail impressions `5000` and click-through `4.2`. `.labels` is `null` with `not registered`; `/api/pieces/t01-A2` has `labels.job` `trust`.
- **Not found.** `curl -s -w '%{http_code}' "$URL/api/pieces/nope"` ends `404`.
- **Stop.** `kill -INT $SERVE_PID; wait $SERVE_PID; echo "exit=$?"` gives `exit=0`.

## Gotchas

- `CA_NOW` is read once when `ca serve` starts; restart it to judge at another clock.
- What is due depends on the clock: the fixtures are dated January to March 2026 and the checkout fixtures November 2026, so no single clock shows everything.
- The routes a due read opens (`/api/batches/...`, `/api/posts/.../packaging/...`) are answered by the decision routes issue; until then they are 404.
- Kill the server before Cleanup; it is the one thing a drive leaves running.

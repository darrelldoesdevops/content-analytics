Superseded by [the map issue #1](https://github.com/darrelldoesdevops/content-analytics/issues/1) and its decision tickets. Kept for history only.

# Decisions so far

Seed from the 2026-11-29 session in `../youtube-research` that led to this repo. It records what Darrell decided and what was measured. It does not plan the work; open questions at the end are his to answer.

## Why this repo exists

The review hub in `youtube-research/review-hub/` grew cumbersome. Code tripled in 18 days (588 → 1,798 lines), almost all from the Performance, Retrospective and packaging-library pages: about 60% of the hub's JavaScript and all 8,000 lines of its data files. Those pages have nothing to do with approving production work.

## Decided by Darrell

| Decision | Detail |
|---|---|
| Analytics becomes its own product in its own repo | This repo, `content-analytics`, next to `youtube-research` |
| This repo owns both halves | Collecting the channel's own metrics, and the app where he reviews them and makes decisions |
| The content repo pulls from here | `youtube-research` consumes analytics from this repo; it stops collecting its own |
| The review hub stays in `youtube-research` | It shrinks to queue, verdicts and Send |

## Recommended, not yet decided

| Recommendation | Reason |
|---|---|
| Hand data back as a committed, dated snapshot in `youtube-research`, refreshed by one command | Agents there must work cold (Codex, headless) without this repo checked out |
| Conclusions drawn from the numbers are written into `youtube-research/context/` | That is what agents compile videos from |
| Keep sales and Stripe detail on this side only | No production consumer needs it |
| Cut the hub pages out first, build collection here second, swap the content repo to the snapshot last | The manual path must keep working until the new one does |
| Go over Rust, unless learning Rust is the goal | The work is mostly collection (API clients, scheduled pulls) |

## What exists today (in `youtube-research`)

Collection is almost entirely manual. No scheduler exists.

| Source | How it is collected now | Where |
|---|---|---|
| YouTube Analytics API | OAuth script, run by hand, not run since July | `scripts/yt-auth.mjs`, `yt-analytics.mjs`, `retention-by-day.mjs`; credentials in gitignored `.yt-token.json`, `client_secret.json` |
| TikTok Studio, YouTube Studio | Manual and browser exports, hand-transcribed tables | `context/analytics-data/2026-11-14/`, `2026-11-27/` |
| Vercel Web Analytics (checkout traffic) | `vercel api` CLI, read-only | `context/analytics-data/2026-11-28/checkout-card-correlation/` |
| Stripe sales | Hand-entered aggregates | `review-hub/performance-data.json`, `checkout-traffic.json`, `sales-attribution.md`; source code in `../nine-projects-checkout/` |
| TikTok LIVE Center, Studio live numbers | Screenshots and prose | `live/live-log.md`, per-stream harvest files |
| Skool, email | No collector found | n/a |

Viewer code that moves: `review-hub/performance.js`, `retrospective.js`, `overview.js` (the Performance half), `refresh-performance.py`, `overview.css`, `retrospective.css`, `test-overview.cjs`, `test-retrospective.cjs`, and lines 92-175 of `review-hub/CONTEXT.md`.

## What stays in `youtube-research`

- Outside research on other creators: `scripts/outlier-scan.mjs`, `search-demand.mjs`, `shortform-pool.py`, `context/format-library.md`, thumbnail and carousel research.
- Sandcastles material, even though it currently sits inside `context/analytics-data/`: `packaging-library.json`, `sandcastles-packaging-evidence.json`, `query-sandcastles-packaging.py`, `curate-packaging-sources.py`. Its viewer lives inside the Performance page today and needs a home on that side.
- Per-stream `retrospective.md` post-mortems and the live log.

## What the content repo needs handed back

From the consumers found there (about a dozen, all prose or templates except one CSV):

1. Checkout visits since 2026-11-23 against the goal of 1,000, with an as-of date.
2. Per-post observations at 24h, 72h and 7d: publish time, views, profile visits, follows, average watch seconds, completion, likes, comments, shares, saves. Missing stays null, never zero. The first Shorts batch review (sc01) is due 2026-12-07.
3. Per-video YouTube impressions and click-through by traffic source over a stated window, plus 72h and 7d views.
4. Own post catalog for ideation: platform, id, title, publish date, format, duration, views, likes, comments, snapshot date.
5. Account totals with explicit windows: TikTok views, profile visits, net follows; YouTube views, watch hours, net subscribers.
6. Live session numbers per stream: views, unique viewers, peak and average concurrents, follows.

## Constraints carried over

- Darrell is red-green colourblind: carry meaning with luminance and blue/yellow, never red vs green.
- The Performance page was rejected twice (2026-11-21, 2026-11-28) for reading like a report; he wants a page he makes decisions on.
- Known data-quality issue: owner and QA traffic is not excluded from checkout visitor counts.
- This repo holds sales data and OAuth credentials: private, credentials gitignored.

## Open, his to answer

- What decisions he wants the app to help him make, and how often.
- How much collection to automate versus keep as exports, per platform.
- The exact hand-back form and who triggers a refresh.
- Language and stack.
- Whether Skool or email metrics belong here.

## Not verified

- Whether Skool or email metrics exist anywhere.
- Analytics consumers inside individual `live/streams/*` folders beyond the harvest files.

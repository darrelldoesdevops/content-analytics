# What in the content creation repo reads analytics today

Answers issue #7. Read-only survey of `~/darrelldoesdevops/youtube-research` at commit `d679571` (2026-11-29). Paths below are relative to that repo; `file:N` is a line reference checked by opening the file. Secrets (`.env`, `.yt-token.json`, `client_secret.json`), `node_modules/`, `.scratch/` (a merge backup) and third-party rulebook copies were not opened.

## Answer in brief

- About 40 files read Darrell's own numbers. Almost all are agent instructions written in prose. Only three structured consumers exist: the hub Performance/Retrospective pages (JSON), the sc01 observation sheet (CSV), and the sc01 `own-*.py` scripts (JSON from `yt-dlp`).
- The six needs listed in `docs/decisions-so-far.md` hold, but each is narrower than what the files ask for. Corrections are below. The biggest gaps are long-form retention, the per-source YouTube fields in the sc01 CSV, a 48h check-in for carousels, and Twitch in the live numbers.
- Moving `overview.js` and `overview.css` as listed would break the hub's front page. `overview.js` also renders **Work**, the default view, and `overview.css` styles the nav bar and Work rows. `retrospective.js` renders the packaging library, which stays in the content creation repo.
- Two consumers read files git does not track (`_work/` is ignored): `_work/sandcastles-2026-11-24/own-tiktok-corpus.json` and the sc01 batch's `_work/performance/`. A headless or Codex run on a fresh checkout cannot see them.
- An email metric is read: the live log has a "Scans in Loops" column. The map lists Skool and email as out of scope because nothing reads them, and that is not quite true.

## 1. Inventory of consumers

Freshness key: **check-in** = within about an hour of the 24h/72h/7d due time (`shorts/batches/sc01-…/performance-hypotheses.md:120`); **review** = current as of the decision being made; **T+1** = the day after a stream; **dated** = any dated snapshot works as long as its date is shown.

### 1a. Pages and scripts (structured)

| File | What it is | Numbers it reads | From | Form | Fresh |
|---|---|---|---|---|---|
| `review-hub/performance.js` | Hub page (Performance) | Checkout goal (`checkout_traffic.goal`, :80, :165), account windows 14/28/90 buckets, post Observations, YouTube CTR by format and source (:203), LIVE sessions, Stripe aggregates | `performance-data.json`, `checkout-traffic.json` | JSON | review |
| `review-hub/retrospective.js` | Hub page (Retrospective) | Published-content catalog with view deltas (:101), sc01 forecast (:95), checkout traffic panel (:98); also hosts the packaging library (:90) | `content-snapshots.json`, `sc01-hypotheses.json`, `checkout-traffic.json`, `packaging-library.json` | JSON | dated |
| `review-hub/overview.js` | Hub router plus Work view | Loads the four Performance data files (:14) | as above | JSON | n/a |
| `review-hub/refresh-performance.py` | Local importer | TikTok overview, follower history, content CSVs; YouTube 28d content and totals (:18-42) | `context/analytics-data/<date>/` | CSV in, JSON out (`performance-data.json`, :65) | dated |
| `review-hub/test-overview.cjs`, `test-retrospective.cjs` | Tests | The same data files (:5, :126; :8, :47, :63) | hub JSON | JSON | n/a |
| `scripts/yt-analytics.mjs` | YouTube Analytics API puller | Per video: views, watch minutes, avg view duration/percentage, subs gained/lost, likes, comments, shares (:95-96); views by traffic source (:102-103); 5-point retention (:110) | YouTube Analytics API, OAuth | Markdown out | ~72h pull |
| `scripts/retention-by-day.mjs` | YouTube Analytics API puller | 100-point retention curve per day window (`audienceWatchRatio`, `relativeRetentionPerformance`, :97-98) | YouTube Analytics API | table | 72h pull |
| `shorts/batches/sc01-…/pipeline/own-build.py` | One-off ideation script | Own TikTok posts: id, date, views, likes, comments, saves, shares, duration, title, transcript (:3, :15) | `yt-dlp` profile dump `_work/sandcastles-2026-11-24/raw/tt-profile.json` (untracked) | JSON | dated |
| `…/pipeline/own-join.py`, `own-voice.py` | One-off scripts | The corpus above, scored relative to nearby posts (`rel`) (:4; :7) | `own/corpus.json` | JSON | dated |
| `shorts/batches/sc01-…/performance-observations.csv` | Observation sheet, 63 rows = 7 posts × 3 platforms × 3 Check-ins, all empty | 34 columns: publish times, actual age, views, engaged views, accounts reached, likes, comments, shares, saves, attributed profile visits and follows, avg watch seconds, completion, project-question authors, thumbnail impressions/CTR, watch time from impressions, shown in feed, stayed to watch, avg % viewed, and paths to traffic-source and retention evidence (header line 1) | Studio screens by hand | CSV | check-in |
| `context/analytics-data/2026-11-28/checkout-card-correlation/collect.py` | Read-only Vercel capture | Checkout visitors per card window (:2) | `vercel api` | JSON/CSV | dated |

### 1b. Agent instructions and templates (prose)

| File | What it is | Numbers it reads | Form | Fresh |
|---|---|---|---|---|
| `templates/publish.md:72-75` | Long-form publish template | Runs `yt-analytics.mjs`; "analytics pull at ~72h" | prose | 72h |
| `templates/archive.md:35` | Archive template | Waits for the 72h pull before deleting the local release | prose (gate) | 72h |
| `templates/package.md:77` | Packaging template | "Same-age/source results at 72h and 7d, raw counts" per video | prose | check-in |
| `templates/short-form-round.md:22, :58-59` | Shorts idea round | Own TikTok corpus; "1,000 visits is roughly 200–330K views"; "use the table in the context doc, re-run only after 20+ new posts" | JSON (`_work/`, untracked) + prose | dated |
| `context/short-form-ideation.md:144-166` | Ideation reference | Hit rates over 123 own TikTok posts (2x vs nearest 10), median views by era | Markdown table | dated (re-run after 20+ posts) |
| `context/short-form-ideation.md:179-182` | same | Profile visits per 100 views (1.97 → 2.69); "look at the checkout page at about 300 visits, then at 1,000" | prose | review |
| `context/short-form-ideation.md:205, :250` | same | Sandcastles `get_channel_recap` works on `@darrelltang`; `yt-dlp` gets all public posts with views, likes, saves, duration | prose (source pointers) | n/a |
| `context/STRATEGY.md:42` | Strategy | 1,000 new checkout visits from 2026-11-23 | prose | review |
| `context/operations.md:76-92` | Post-publish ritual | CTR against the channel's own average, retention graph, regular viewers, traffic-source mix, impressions growth; per-video check ~48h, weekly channel pass | prose | 48h / weekly |
| `context/distribution-mechanics.md:41-49, :180-195` | Reference | Video 1 impressions/CTR; Live-05 replay impressions/CTR/views by source; "read CTR per traffic source, never the total" | Markdown table | dated |
| `context/packaging-process.md:66, :88-92, :102` | Packaging process | At 72h and 7d: impressions/CTR by source, opening/watch metrics, intent/checkout evidence | prose | check-in |
| `context/thumbnail-playbook.md:188` | Thumbnail reference | Home, Search, channel-page impressions/CTR separately; stayed-to-watch and retention | prose | check-in |
| `context/shorts-thumbnail-research-2026-11-27.md:33-46, :74` | Research note | One Short's views/impressions/CTR/AVD by source, Oct 30–Nov 26; sc01 as baseline | Markdown table | dated |
| `context/dm-funnel-survey-2026-11.md:57-59` | DM funnel research | Own views → profile visit 2.0% (365d), 3.0% (7d); 0.16% unprompted comments | Markdown table | dated |
| `context/ideation-playbook.md:38, :95` | Ideation | "No own-channel baseline" yet; after publish score scan clicks / Skool joins (legacy) | prose | n/a |
| `shorts/10-candidate-map/CONTEXT.md:56`, `shorts/20-cut-plan/CONTEXT.md:184` | Shorts stages | Record opening type so retention and views can be compared by opening (future read) | prose | future |
| `shorts/40-package/CONTEXT.md:103` | Shorts packaging | Live06 16:9 got 0.5% CTR on 2,421 Suggested impressions (baked-in fact) | prose | dated |
| `shorts/50-release/CONTEXT.md:79` | Shorts release | Later Observations: platform, capture time, age, available metrics only, missing = unknown | prose | check-in |
| `shorts/text-hooks.md:11, :15` | Hook rules | Thumbnail impressions/CTR by surface; one Short's Search/Home/feed views | prose | dated |
| `shorts/batches/sc01-…/README.md:46, :73` | Batch record | 1,000-visit goal; capture 21 Posts at 24h/72h/7d | prose | check-in |
| `shorts/batches/sc01-…/performance-hypotheses.md:35, :47, :71, :107, :120-128` | Frozen forecast | Own cumulative views used as analogues; collection protocol; checkout visitors Nov 28–Dec 4 vs Nov 21–27, then Nov 28–Dec 11 vs Nov 14–27 | prose | check-in; reviews Dec 7 and Dec 11 at 17:00 PT |
| `shorts/batches/sc01-…/performance-results.md:5, :11-27` | Results record | Outcomes plus checkout windows; evidence under `_work/performance/` (untracked) | prose | review |
| `shorts/batches/sc02-6x5-grid-2026-11-28/README.md:14` | Batch record | Formats "checked against his own hit rates" (from `short-form-ideation.md`) | prose | dated |
| `workflows/carousels/10-source/CONTEXT.md:10` | Carousel source stage | "For Darrell's video, record qualified actions when available" | prose | review |
| `workflows/carousels/50-release-learn/CONTEXT.md:14` | Carousel learn stage | At **48h** and 7d: views/reach, saves/shares with denominators, profile actions, tracked visits/purchases | prose | 48h / 7d |
| `live/CLAUDE.md:22`, `live/CONTEXT.md:62` | Live routing | "Per-stream numbers" live in `live-log.md` | prose | n/a |
| `live/live-log.md:5-13` | Live log | Per stream and platform (YT, TikTok, Twitch): peak/avg concurrents, uniques, total views, active watchers, avg watch, top-viewer minutes, comments, new follows, SCAN bites, **Scans in Loops**, Paid | Markdown table | T+1 |
| `live/10-announce/CONTEXT.md:3`, `live/50-next/CONTEXT.md:3` | Live stages | Read `live-log.md` (mainly lessons and owed questions; numbers come along) | prose | T+1 |
| `live/30-harvest/CONTEXT.md:5, :26, :29` | Live harvest | LIVE Center session analytics; replay-card views vs uniques; "pending, never zero"; Browse impressions in the first ~72h; "check Loops" on full harvest | prose (writer) | T+0/T+1 |
| `live/40-repackage/replay/CONTEXT.md:28` | Replay packaging | Replay CTR per traffic source | prose | 72h |
| `live/60-archive/CONTEXT.md:3` | Archive | Waits for "its 72-hour pull" | prose (gate) | 72h |
| `live/_templates/stream/STATUS.md:19` | Stream template | T+1 retrospective and live-log row | prose | T+1 |
| `rig/preflight.md:37` | Stream checklist | "Capture … available analytics. Mark processing data pending" | prose (writer) | T+0 |
| `AGENTS.md:30, :54` | Root agent rules | Conversion over views; "use his own numbers as a check" | prose | n/a |

### 1c. Per-stream folders (`live/streams/*`), checked one by one

| Stream | Files that hold or read own numbers |
|---|---|
| 01 (08-29) | None found beyond chat exports |
| 02 (09-12) | `transcript/analysis.md:116-119` (spoken viewer counts, Twitch VOD views) |
| 03 (09-26) | `transcript/analysis.md:178` (LIVE Center: views, unique, ccv, follows); `archive.md:30` (72h gate skipped by request); `tiktok-live-center-analytics.png` (screenshot) |
| 04 (10-10) | `transcript/analysis.md:263` (reads `tiktok-live-center-analytics.png`) |
| 05 (10-24) | `replay.md:23-25` (YT replay views, uniques, watch hours, AVD, impressions, CTR, subs; Twitch summary); `STATUS.md:13, :44` (gaps); `transcript/analysis.md:466`; `deck-spec.md:80` (LIVE Center US share used on a slide) |
| 06 (11-07) | `tiktok-harvest.md`, `youtube-harvest.md`, `twitch-harvest.md`; `STATUS.md:31-35`; `README.md:12, :24`; `source.md:32`; `retrospective.md` |
| 07 (11-21) | `harvest.md:19-51`; `retrospective.md:3-9` (compares uniques, peak, avg watch with live-06); `shorts-workflow/40-package/output/packaging-audit.md:19, :46, :118` (own Home/Suggested CTR; proposes a live-07 per-source observation sheet copied from sc01) |
| cs01 | None |

Also found: `videos/launch-01-…/analytics.md` and `videos/launch-02-…/analytics.md` (72h pull records: Studio Reach plus API), and `videos/shorts-bridge-research.md:61, :122` (points at `yt-analytics.mjs` for traffic sources).

### 1d. Dated readouts that agents read

`context/analytics-2026-11-14.md`, `-11-16`, `-11-20`, `-11-22`, `-11-27`, `context/checkout-card-correlation-2026-11-28.md`, `context/youtube-ctr-2026-11-28.md`. These are written conclusions from the numbers. They are linked from `review-hub/CONTEXT.md`, `performance-data.json`, `dm-funnel-survey-2026-11.md`, sc01 `performance-hypotheses.md` and the live-07 packaging audit. `AGENTS.md:60-80` does not list them.

## 2. The seed list, confirmed or corrected

| # | Seed item | Verdict | Correction |
|---|---|---|---|
| 1 | Checkout visits since 2026-11-23 against 1,000, with as-of date | **Confirmed** | Read by `STRATEGY.md:42`, sc01 `README.md:46`, `short-form-ideation.md:182` (wants a check at ~300 and 1,000), `performance.js:80`. sc01 also needs **windowed comparisons** (Nov 28–Dec 4 vs Nov 21–27; Nov 28–Dec 11 vs Nov 14–27), plus a partial-day flag and timezone (`performance-hypotheses.md:124`) |
| 2 | Per-post Observations at 24h/72h/7d | **Confirmed, incomplete** | The CSV has 34 columns, more than the seed lists: engaged views, accounts reached (Instagram), actual age, project-question authors, thumbnail impressions/CTR, watch time from impressions, shown in feed, stayed to watch, avg % viewed, and paths to traffic-source and retention evidence. Carousels add a **48h** Check-in (`50-release-learn:14`) |
| 3 | YouTube impressions and CTR by traffic source over a window, plus 72h/7d views | **Confirmed, incomplete** | Long-form also needs **retention curves**, avg view duration/percentage, subs gained/lost and **regular viewers** (`operations.md:78-83`; `yt-analytics.mjs:95-110`; `retention-by-day.mjs:97`). No collector exists for regular viewers |
| 4 | Own post catalog: platform, id, title, publish date, format, duration, views, likes, comments, snapshot date | **Confirmed, incomplete** | Add **saves and shares** (`own-build.py:15`) and the relative score against nearby posts (`rel`, `short-form-ideation.md:145`). Transcripts are joined to the catalog but are not analytics. Today it is TikTok-only and kept in untracked `_work/` |
| 5 | Account totals with explicit windows | **Confirmed** | Views → profile-visit rate over 365d and 7d is read directly (`dm-funnel-survey:57`, `short-form-ideation.md:180`) |
| 6 | Live session numbers per stream | **Confirmed, incomplete** | Add total views, active watchers, avg watch, comments, top-viewer minutes, Paid, SCAN bites and Loops sign-ups (`live-log.md:5`). **Twitch** is read on every row, and Twitch is not a version 1 Platform. YouTube replay impressions/CTR by source (`replay/CONTEXT.md:28`) |

## 3. Files that move with Performance and Retrospective, and what still depends on them

The seed list (`performance.js`, `retrospective.js`, `overview.js`, `refresh-performance.py`, `overview.css`, `retrospective.css`, `test-overview.cjs`, `test-retrospective.cjs`, `CONTEXT.md:92-175`) is complete for the viewer code. The section runs from line 92 to the end of the file at line 175. It leaves out the data those pages load:

| Data file | Moves? | Note |
|---|---|---|
| `performance-data.json`, `checkout-traffic.json`, `content-snapshots.json`, `sales-attribution.md` | Own-channel; moves | Stripe aggregates are in `performance-data.json.sales` |
| `sc01-hypotheses.json` | Moves with Retrospective, or stays with the batch | Batch README says "the Performance hub shows the same frozen forecast" (`sc01 README.md:73`) |
| `packaging-library.json` | **Stays** (research on others) | Loaded by `overview.js:14`, rendered by `retrospective.js:90` |

What stays in the hub but depends on the moving files:

| Dependent | Line | Dependency | What breaks |
|---|---|---|---|
| `hub.js` | 34-36 | `HubOverview.show('work')` when there is no `?stream` | The hub's front page (Work) lives in `overview.js:18-27`. Moving `overview.js` whole removes it |
| `overview.css` | 1-5, 11-13 | `.hub-nav`, `body.overview` layout, Work rows | The nav bar and Work layout lose their styles. Split the file; don't move it whole |
| `index.html` | 293-294, 316, 338-340 | Two stylesheet links, the Performance nav link, three script tags | Links that return 404 and a dead nav item |
| `test-overview.cjs` | 22 | Tests the Work view | That test has to stay or be rewritten |
| `CONTEXT.md` | 94, 102 | Line 94 describes Work; line 102's check command runs `test-overview.cjs` | Part of the section stays |
| `serve.py` | 12-17 | `CONTEXT_FILES` allowlist exists only for the packaging panel's links | It becomes dead, or moves with the packaging viewer |
| `retrospective.js` | 90, 127 | Hosts the packaging library and its jump link | The packaging viewer (which stays) needs a new home before `retrospective.js` moves |
| `context/packaging-process.md` | 46 | "Performance → Packaging library" | Broken pointer |
| `templates/package.md` | 8 | "the hub's Packaging library" | Broken pointer |
| `context/format-library.md` | 48 | "The hub's Packaging library shows six starter references" | Broken pointer |
| `test-strategy.cjs` | 8 | `hub.js` only | Unaffected |

## 4. Own-channel analytics versus research on other creators

| Own-channel (Darrell's numbers: the version 1 scope) | Research on other creators (stays in the content creation repo) |
|---|---|
| `scripts/yt-auth.mjs`, `yt-analytics.mjs`, `retention-by-day.mjs` | `scripts/outlier-scan.mjs`, `search-demand.mjs`, `course-structure.mjs`, `shortform-pool.py` |
| `review-hub/performance*.js/json`, `retrospective.js` (minus packaging panel), `checkout-traffic.json`, `content-snapshots.json`, `sales-attribution.md`, `refresh-performance.py` | `review-hub/packaging-library.json` and the packaging panel in `retrospective.js:90` |
| `context/analytics-data/2026-11-14/`, `-11-16/`, `-11-27/` (Studio exports, `studio-counts.tsv`, `build-snapshot.py`, `extract-youtube.py`, `shorts-source-ctr.json`), `-11-28/` (checkout goal, card correlation, CTR by format) | `context/analytics-data/2026-11-27/sandcastles-packaging-evidence.json`, `query-sandcastles-packaging.py`, `curate-packaging-sources.py` (Sandcastles, filed under analytics-data) |
| `context/analytics-*.md`, `checkout-card-correlation-2026-11-28.md`, `youtube-ctr-2026-11-28.md` | `context/format-library.md`, `kallaway-tactics.*`, `packaging-process.md` reference lanes |
| `live/live-log.md`, per-stream harvest/STATUS/retrospective numbers | `shorts/batches/sc01-…/source-packaging.*`, `pipeline/2-final.py`, `3-map28.py`, `4-queue.py`, `build-source-packaging-2026-11-27.py`, `ideas.json` |
| sc01 `performance-observations.csv`, `performance-results.md` | `shorts/batches/sc02-…/raw/top-*-watchlist-365d.json`, `pipeline/layouts-stats.py`, `textlist-*.py` |
| sc01 `pipeline/own-build.py`, `own-join.py`, `own-voice.py`; `_work/sandcastles-2026-11-24/own-tiktok-corpus.json` | `_work/sandcastles-2026-11-24/cands.json`, `final60.json`, `map28.json`; `_work/outliers/`, `_work/search-demand/`, `_work/packaging/` |
| `videos/launch-0*/analytics.md` | `workflows/carousels/sandcastles-verification.md`, external sources in `10-source` |

Files that mix both, where the own-channel part reads from this repo and the rest stays: `context/short-form-ideation.md` (own: :144-166, :179-182; others: :168-177, :184-217), sc01 `performance-hypotheses.md` ("Own evidence" vs "Outside lead" paragraphs), `context/shorts-thumbnail-research-2026-11-27.md` (own check at :33-46), sc02 `README.md:14`, `review-hub/retrospective.js`.

## Not verified

- **Loops.** The live log's "Scans in Loops" (`live-log.md:5`, :89 "0 Loops signups") and `30-harvest/CONTEXT.md:29` read sign-ups to the scan lead magnet. I take Loops to be the email tool, but no file in the repo says so. No collector was found.
- **Skool.** No file reads Skool metrics today. `ideation-playbook.md:95` still names Skool joins as an after-publish score, and `AGENTS.md:30` retired that metric.
- **Contents of untracked `_work/`.** I checked the shape of `own-tiktok-corpus.json` (123 rows; fields id, date, views, likes, comments, saves, shares, dur, title, text, words, era, rel). Its input, `_work/sandcastles-2026-11-24/raw/tt-profile.json`, is a `yt-dlp` dump of 123 entries with view, like, comment, repost and save counts. The sc01 `_work/performance/` folder named in `performance-results.md:5` does not exist yet.
- **Screenshots.** The `tiktok-live-center-analytics.png` files and the harvest evidence images hold numbers; I did not read the images.
- **`../nine-projects-checkout/`.** Not opened. The decisions doc names it as the Stripe source.
- **Sandcastles own-channel tools.** `get_channel_recap` on `@darrelltang` is said to work (`short-form-ideation.md:205`). No file calls `get_personal_analytics`, and no instruction routes own numbers through Sandcastles.
- **`workflows/clip-selection/research/evidence.md:20, :111`** proposes reading Shorts post-publish metrics against a channel baseline. `AGENTS.md:70` says that workflow is not in production, so I did not count it as a consumer.

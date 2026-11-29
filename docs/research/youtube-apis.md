# YouTube APIs for a creator's own channel

**Question:** What can the YouTube Data API v3, YouTube Analytics API v2, and YouTube Reporting API provide for a creator's own channel, and under what limits?

**Date researched:** 2026-11-29 (primary sources only: developers.google.com, support.google.com)

## Answer in brief

- **Point-in-time readings (24h / 72h / 7d):** only by polling the Data API yourself (`videos.list` or `videos.batchGetStats`, 1 unit each). That gives views, likes and comments, and nothing else. The Analytics and Reporting APIs go down to **day** buckets in Pacific time, with no hour dimension, and their data lags **48-72h** ([data model][dm], [dimensions][dims]).
- **Impressions and CTR:** available **only in Reporting API bulk reports** (`channel_reach_basic_a1`, `channel_reach_combined_a1`, added 2026-01-15). The combined report breaks them down per video, per day and per `traffic_source_type`. The Analytics API (Targeted Queries) metrics list has **no** impression or CTR metric ([rev history][rev], [reporting channel reports][rcr], [metrics][mets]).
- **Shorts, long-form and live:** split them with `creatorContentType` (Analytics API) and `liveOrOnDemand` / `live_or_on_demand`. `engagedViews` keeps the old view-counting method. Public `views` now count from the first frame for every format (2026-08-27) and include TV co-views (2026-11-16) ([rev][rev]).
- **Livestreams:** the Analytics API has `averageConcurrentViewers` and `peakConcurrentViewers`, with a per-minute `livestreamPosition` dimension. The Data API `concurrentViewers` exists only while the stream is live. No API metric for unique viewers was found (`uniques` was deprecated in 2016).
- **Auth:** an app whose consent screen is in "Testing" status gets refresh tokens that **expire after 7 days**. "Personal mode", or moving the app to "In production" (unverified, 100-user lifetime cap), avoids that ([OAuth2][oauth], [publishing status][pub], [verification][ver]).

## 1. Per-video numbers at a point in time

| Metric | Data API v3 `videos.list` / `batchGetStats` (live-ish cumulative) | Analytics API v2 (`reports.query`) | Reporting API bulk |
|---|---|---|---|
| views | `statistics.viewCount` ([videos][vid]) | `views`, `engagedViews` ([metrics][mets]) | `views`, `engaged_views` ([rcr][rcr]) |
| likes | `likeCount` ([videos][vid]) | `likes` ([metrics][mets]) | `likes` in `channel_basic_a3` ([rcr][rcr]) |
| comments | `commentCount` ([videos][vid]) | `comments` ([metrics][mets]) | `comments` ([rcr][rcr]) |
| shares | not in `statistics` ([videos][vid]) | `shares` ([metrics][mets]) | `shares` ([rcr][rcr]) |
| averageViewDuration | not available | `averageViewDuration` (seconds) ([metrics][mets]) | `average_view_duration_seconds` ([rcr][rcr]) |
| averageViewPercentage | not available | `averageViewPercentage` ([metrics][mets]) | `average_view_duration_percentage` ([rcr][rcr]) |
| Retention curve | not available | `audienceWatchRatio`, `relativeRetentionPerformance` by `elapsedVideoTimeRatio`. Requires a single-video filter ([channel reports][acr]) | n/a |

**Confirmed by docs**
- `day` aggregates by day. `month` aggregates by calendar month. The dimensions list has **no hour dimension** ([dims][dims]).
- Reporting API reports cover one day, from 12:00 AM to 11:59 PM PST (UTC-8), and are generated daily ([reports][rep]).
- Analytics `endDate` returns data only up to "the last day for which all requested metrics are fully processed". Typical latency is 48-72h ([dm][dm]).
- `viewCount` "counts views the moment a video begins to play" for all formats and includes TV co-views ([videos][vid]).
- `videos.list` costs 1 unit and accepts a comma-separated `id` list, with `maxResults` from 1 to 50 ([videos.list][vlist]).
- `videos.batchGetStats` (added 2026-06-03) returns `viewCount`, `likeCount`, `commentCount` and `snippet.publishTime`. It costs 1 unit from its own bucket of 10,000/day ([batchGetStats][bgs], [Data API rev][drev]).
- Studio Realtime shows the last 48 hours or the last 60 minutes, but only in the Studio UI ([Studio overview][ov]).

**Inferred**
- Exact 24h / 72h / 7d readings are possible only by polling the Data API on a schedule keyed to `publishedAt`. That covers views, likes and comments only.
- Duration, percentage watched and shares come in daily buckets, settled 2-3 days later. A "first 24h" window is therefore really "publish day (PT)" or "publish day + 1".
- A video published at, say, 6 PM PT gets only about 6h in its first `day` bucket.

## 2. Impressions and impression CTR

| Source | Available? | Dimensions | Evidence |
|---|---|---|---|
| Analytics API (Targeted Queries) | **No** impression or CTR metric in the metrics list. Only card, annotation and ad impressions | n/a | [metrics][mets] |
| Reporting API `channel_reach_basic_a1` | Yes: `video_thumbnail_impressions`, `video_thumbnail_impressions_ctr` | date, channel_id, video_id | [rcr][rcr] |
| Reporting API `channel_reach_combined_a1` | Yes (same metrics) | + `traffic_source_type`, `traffic_source_detail`, `operating_system`, `device_type` | [rcr][rcr] |
| Studio | Yes (Reach tab) | UI | [impressions help][imp] |

**Confirmed by docs**
- Reach reports were added to the **Reporting API** on **2026-01-15** for channels and content owners. The entry does not mention the Analytics API ([rev][rev]).
- An impression is counted when the thumbnail is shown for more than 1 second with at least 50% visible. CTR = clicks / impressions ([reporting metrics][rmets], [impressions help][imp]).
- Impressions are **not** counted on external sites or apps, the mobile web, YouTube Kids, YouTube Music, cards and end screens, email or notifications, or background tabs ([impressions help][imp]).
- For Shorts, Studio shows "Shown in feed" and "Viewed (vs. swiped away)" ([content reach help][reach]). No API metric with these names was found in the [metrics][mets] or [reporting metrics][rmets] lists.

**Inferred**
- Per-video impressions by traffic source for a window means pulling the daily `channel_reach_combined_a1` files and summing them. A window CTR has to be recomputed from impressions, because daily CTRs cannot be averaged.
- The first reach report arrives about 48h after the job is created, and the job backfills only the previous 30 days ([reports][rep]).

## 3. Shorts vs long-form vs livestreams

**Confirmed by docs**
- `creatorContentType` values: `LIVE_STREAM`, `SHORTS`, `STORY`, `VIDEO_ON_DEMAND`, `UNSPECIFIED`. It was added on 2022-12-15 ([dims][dims], [rev][rev]).
- `creatorContentType` is optional in traffic source, top videos, playback location, device, demographics and day/month time-period reports. It is **not** available in basic stats, audience retention or concurrent viewers reports ([acr][acr]).
- `liveOrOnDemand` (`LIVE` / `ON_DEMAND`) describes whether the activity happened during the live broadcast. It cannot be combined with `averageViewPercentage` ([dims][dims], [acr][acr]).
- In the Reporting API, `live_or_on_demand` is a dimension of `channel_basic_a3` and `channel_combined_a3` ([rcr][rcr]).
- Since 2025-03-31, Shorts `views` count every start or replay. `engagedViews` keeps the previous method (Targeted Queries from 2025-04-30, bulk `engaged_views` from 2025-06-30) ([rev][rev]).
- Since 2026-08-27, public views count from the first frame for all formats. Monetization and "core analytics (click-through rate, average view duration)" stay based on engaged views ([rev][rev]).
- Since 2026-11-16, `views`, watch time and concurrent viewers include TV co-views ([rev][rev], [metrics][mets]).
- `insightTrafficSourceType` has a `SHORTS` value, meaning the viewer swiped in from the Shorts feed ([dims][dims]).
- Playback location now includes `SHORTS_FEED` and `IMMERSIVE_LIVE_FEED` (2026-11-06) ([rev][rev]).

**Inferred**
- To compare Shorts and long-form on equal terms, use `engagedViews`. `views` inflates Shorts with replays.

## 4. Channel totals for a window

| Metric | API | Source |
|---|---|---|
| views / engagedViews | Analytics `reports.query` with `ids=channel==MINE`, any start/end date, optional `day`/`month` | [metrics][mets], [acr][acr] |
| estimatedMinutesWatched (divide by 60 for watch hours) | Analytics; bulk `watch_time_minutes` | [metrics][mets], [rcr][rcr] |
| subscribersGained / subscribersLost | Analytics; bulk `subscribers_gained/lost` | [metrics][mets], [rcr][rcr] |

- Traffic source queries return an error when videos x days > 50,000 (since 2024-11-18) ([rev][rev], [acr][acr]).
- Top videos reports: `maxResults` must be 200 or less, and a sort is required ([acr][acr]).

## 5. Livestream numbers

| Number | Where | Source |
|---|---|---|
| Concurrent viewers right now | Data API `liveStreamingDetails.concurrentViewers`. Present only while the broadcast has viewers. "YouTube stops tracking ... when the broadcast ends" | [videos][vid] |
| Peak / average concurrent | Analytics `peakConcurrentViewers`, `averageConcurrentViewers`. "Concurrent viewers" report, `video` filter required, optional `livestreamPosition` (per minute). Added 2024-05-06 | [metrics][mets], [acr][acr], [rev][rev] |
| Unique viewers | **No API metric found.** `uniques` was deprecated on 2016-09-27 (cookie-based). Studio "unique viewers" is estimated from engaged views, excludes co-viewers, and is limited to periods of up to 90 days | [rev][rev], [unique viewers help][uv] |
| Start / end times | `actualStartTime`, `actualEndTime`, `scheduledStartTime` | [videos][vid] |
| Studio live metrics | Peak and average concurrent, hours streamed. Peak concurrents available "within minutes" after the stream ends | [live metrics help][live] |

## 6. Freshness, quota, OAuth

**Freshness / retention**

| Item | Value | Source |
|---|---|---|
| Analytics API latency | "typically ... 48 to 72 hours" | [dm][dm] |
| Reporting API first report | within 48h of job creation (a job created Sep 1 has its Sep 1 report on Sep 3) | [rep][rep] |
| Reporting API backfill on job create | the previous 30 days | [rep][rep] |
| Reporting API retention | 60 days (historical reports: 30 days) | [rep][rep] |
| Reporting API corrections | a backfilled report gets a new report ID for the same period, which should replace the old one | [rep][rep] |

**Quota**

| API | Limit | Source |
|---|---|---|
| Data API default | 10,000 units/day for general endpoints, plus 100 `search.list` calls/day and 100 `videos.insert` calls/day in their own buckets (since 2026-06-01). Resets at midnight PT. Invalid requests cost at least 1 | [quota][quota], [drev][drev] |
| `videos.list` | 1 unit | [vlist][vlist] |
| `search.list` | **1 per call from its own 100/day bucket** (the old cost of 100 units is outdated) | [quota][quota] |
| `videos.batchGetStats` | 1 unit, own bucket of 10,000/day | [drev][drev] |
| Analytics API | "Each API request ... counts as one unit". Limits are shown in the Cloud console Quotas panel. No number is published | [dm][dm] |
| Reporting API | no quota statement in the reports docs | [rep][rep] |

**OAuth scopes**

| Scope | Grants | Source |
|---|---|---|
| `youtube.readonly` | View account; non-monetary `reports.query` | [auth][auth] |
| `yt-analytics.readonly` | Non-monetary Analytics + Reporting reports | [auth][auth] |
| `yt-analytics-monetary.readonly` | Monetary + non-monetary reports | [auth][auth] |

- No YouTube Data, Analytics or Reporting API scope appears on Google's **restricted** scope list. Only `dataportability.youtube.*` scopes do ([restricted][restr]).
- Testing status: up to 100 test users. Authorizations "expire seven days from the time of consent", and refresh tokens expire with them ([pub][pub], [oauth][oauth]).
- In production but unverified: any Google user can authorize after an "unverified app" warning. Lifetime cap of **100 new users**, which cannot be reset ([pub][pub], [ver][ver]).
- Personal mode (sole user, created via the Personal mode onboarding page): no unverified screen, no verification needed ([ver][ver]).
- Other refresh-token limits: revoked after 6 months unused. At most 100 tokens per account per client, and the oldest is silently invalidated ([oauth][oauth]).

## Could not determine

- Whether `youtube.readonly` / `yt-analytics.readonly` are labelled **sensitive**. They are not restricted ([restr][restr]), but the [scopes page][scopes] gives no per-scope label. The Cloud console shows it.
- Whether reach reports include Shorts-feed impressions, or whether Shorts "Shown in feed" is in any API.
- Whether the Analytics API's daily query cap is a specific number (console only).
- Whether Personal mode refresh tokens avoid the 7-day expiry. Inferred yes, since the 7-day rule is tied to "Testing" status, but no doc states it.
- Whether `uniques`, still listed in a time-period report table ([acr][acr]), returns data.
- The maximum number of IDs per `batchGetStats` call.

## Scripts in use today

Read from `~/darrelldoesdevops/youtube-research/scripts/`. The token and secret files were not opened.

| Script | Scopes / API | Reports pulled |
|---|---|---|
| `yt-auth.mjs` | `yt-analytics.readonly` and `youtube.readonly`. Desktop client, loopback on port 4173, `access_type=offline`, `prompt=consent` | none (writes `.yt-token.json`) |
| `yt-analytics.mjs` | Analytics v2 `reports.query` with `ids=channel==MINE`, plus Data v3 `videos.list part=snippet` for title and publish date | (1) summary: `views, estimatedMinutesWatched, averageViewDuration, averageViewPercentage, subscribersGained, subscribersLost, likes, comments, shares`, filtered by video. (2) `insightTrafficSourceType` by views and minutes. (3) retention: `audienceWatchRatio, relativeRetentionPerformance` by `elapsedVideoTimeRatio` |
| `retention-by-day.mjs` | Same client, plus `videos.list part=snippet,contentDetails` | Retention curve for the full range, each of the first N days (`startDate == endDate`), then "later". Says that days below a view threshold come back empty |

Corrections to what the scripts assume:
- `yt-analytics.mjs` says impressions and CTR are "YouTube Studio only". That has been **out of date since 2026-01-15**: the Reporting API now has them ([rev][rev]). The Analytics API still does not, so the comment holds for `reports.query` only.
- `yt-auth.mjs` already expects the "Testing" 7-day expiry. That matches the docs ([oauth][oauth]).
- No new scope is needed for reach reports: `yt-analytics.readonly` already covers Reporting API reports ([auth][auth]). A Reporting job still has to be created (`jobs.create`) before any files exist (inferred from [rep][rep]).

## What this means for the decision

| Ticket bullet | Answer |
|---|---|
| Per-video numbers at 24h / 72h / 7d | **Views, likes and comments only:** poll Data API `videos.list` or `batchGetStats` (1 unit) at publish time + 24h/72h/7d and store the reading. **Shares, average view duration and % viewed:** only as daily (Pacific) totals, settled 48-72h later. The nearest windows are "publish day..publish day+1", "+3 days" and "+7 days", read about 3 days after each window closes. Store these as day-bucket Observations, never as exact-hour ones. |
| Impressions and CTR by traffic source | **Yes by API, but only through Reporting API bulk files** (`channel_reach_combined_a1`: per video, per day, per traffic source). It needs a job created once, reports kept within 60 days, and a 30-day backfill limit, so history older than that comes only from Studio exports. Window CTR = sum of clicks / sum of impressions. |
| Shorts vs long vs live | Split with `creatorContentType` (not in the basic stats or retention reports) and `liveOrOnDemand`. Use `engagedViews` for comparisons across formats. Whether Shorts-feed impressions appear in the reach reports is **not determined**, so Shorts CTR may need Studio. |
| Channel totals for a window | Fully available: `views`, `estimatedMinutesWatched`/60, `subscribersGained - subscribersLost` for any start/end date (Analytics API). |
| Livestream numbers | Peak and average concurrent viewers: **yes** (Analytics "concurrent viewers" report, per video). Unique viewers: **no API**, so it stays manual (Studio). Data API `concurrentViewers` only while the stream is live. |
| Delay, quota, scopes, token life | 48-72h delay for Analytics and Reporting; Data API counts are near-live. Quota is not a constraint at this scale: 10,000 units/day, 1 unit per `videos.list`. The current scopes suffice. In "Testing" status the refresh token **dies after 7 days**, which would break unattended collection. Switch to Personal mode or publish the app unverified (100-user cap, irrelevant here). |

Consequences for the collector design (inferred):
- The YouTube collector needs three sources: a Data API poller on a Check-in schedule, daily Analytics API queries, and a Reporting API file downloader that saves the raw CSVs as dated raw files.
- Reporting API files have to be fetched within 60 days or they are lost, so collection must run at least that often.
- Fix the OAuth app's publishing status before automating, or every collector run after 7 days fails.

[dm]: https://developers.google.com/youtube/analytics/data_model
[dims]: https://developers.google.com/youtube/analytics/dimensions
[mets]: https://developers.google.com/youtube/analytics/metrics
[acr]: https://developers.google.com/youtube/analytics/channel_reports
[rev]: https://developers.google.com/youtube/analytics/revision_history
[rcr]: https://developers.google.com/youtube/reporting/v1/reports/channel_reports
[rmets]: https://developers.google.com/youtube/reporting/v1/reports/metrics
[rep]: https://developers.google.com/youtube/reporting/v1/reports
[auth]: https://developers.google.com/youtube/reporting/guides/authorization
[vid]: https://developers.google.com/youtube/v3/docs/videos
[vlist]: https://developers.google.com/youtube/v3/docs/videos/list
[bgs]: https://developers.google.com/youtube/v3/docs/videos/batchGetStats
[drev]: https://developers.google.com/youtube/v3/revision_history
[quota]: https://developers.google.com/youtube/v3/determine_quota_cost
[oauth]: https://developers.google.com/identity/protocols/oauth2
[scopes]: https://developers.google.com/identity/protocols/oauth2/scopes
[pub]: https://support.google.com/cloud/answer/15549945
[ver]: https://support.google.com/cloud/answer/7454865
[restr]: https://support.google.com/cloud/answer/13464325
[imp]: https://support.google.com/youtube/answer/9314486
[reach]: https://support.google.com/youtube/answer/12220281
[uv]: https://support.google.com/youtube/answer/7577916
[live]: https://support.google.com/youtube/answer/2853833
[ov]: https://support.google.com/youtube/answer/6096647

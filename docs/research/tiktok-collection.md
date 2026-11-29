# TikTok collection: API, export or by hand

Answers issue #4. Docs checked 2026-11-29. Local files read from `~/darrelldoesdevops/youtube-research/context/analytics-data/` (read only).

**Short answer:** No free official API covers the numbers we use for a solo creator.

| Option | What it gives us |
|---|---|
| Display API | Lifetime views, likes, comments and shares only. It runs in sandbox against our own account. |
| Accounts API (TikTok API for Business) | Everything per post: saves, watch time, completion and follows. It only onboards company developers. |
| Studio **Download Data** | ZIPs of CSVs. These cover the account's daily totals and LIVE totals, but only 15 posts and none of their watch or follow detail. |
| By hand | The rest. Scraping the web app is against the Terms of Service. |

## 1. Fields we actually use today

| Use (from `docs/decisions-so-far.md`) | Fields | Where they come from today | Local file |
|---|---|---|---|
| Observations per post | views, likes, comments, shares, favorites (saves), new_followers, avg_watch_seconds, completion_percent, for_you_percent, duration_seconds | Hand-transcribed from Studio post-detail pages | `2026-11-16/tiktok-posts.csv`; `review-hub/performance-data.json` `.posts` |
| Post catalog | id, publish date, runtime, views, likes, comments | Hand-transcribed from the Studio content table (30 posts) | `2026-11-27/studio-counts.tsv`, `README.md` |
| Content export | Video title, Video link, Post time, Total likes, Total comments, Total shares, Total views | Studio **Download Data** (`Content.csv` in a ZIP) | `2026-11-27/tiktok-content-365d.csv`, `2026-11-14/tiktok-content-{28d,365d}-normalized.csv` |
| Account totals per day | Video Views, Profile Views, Likes, Comments, Shares | Studio **Download Data** (`Overview.csv`) | `*/tiktok-overview-365d.csv` |
| Net follows per day | Followers, Difference in followers from previous day | Studio **Download Data** (`FollowerHistory.csv`, plus Gender, TopTerritories, Activity) | `*/tiktok-Follower*.csv` |
| Viewers per day | Total, New and Returning Viewers | Studio export | `2026-11-14/tiktok-viewers-365d.csv` |
| LIVE per day | Views, Unique viewers, Active viewers, Average watch duration, Peak and Average concurrent viewers; Gifters, New followers, Viewers who commented, Likes, Shares; Diamonds, USD; LIVE duration, Total LIVE streams | Studio LIVE export, last 60 days, 4 CSVs | `2026-11-14/tiktok-live-60d-*.csv` |
| LIVE per session | duration_seconds, views, unique_viewers, active_watch_viewers, avg_watch_seconds, peak_concurrent, avg_concurrent, new_followers, comments, likes, shares, diamonds, gifters | One row per stream, built by hand. It matches the daily LIVE export within a few units. | `2026-11-14/live-sessions.csv` |

What the local exports show about their format. This is observed in our files, not documented by TikTok:

- Each tab downloads as a ZIP with 1 to 4 CSVs. The CSVs are UTF-8 with a BOM and quoted fields (`2026-11-27/*.zip`).
- Overview and Follower rows are one per day. Date labels have **no year and no timezone**, for example `"November 27"`. The 2026-11-14 Overview export had skipped and repeated labels (`2026-11-27/README.md`).
- LIVE rows are one per day, dated with a JavaScript date string such as `Fri Nov 06 2026 16:00:00 GMT-0800`. That is UTC midnight shown in Pacific time, so the stream on 2026-09-26 sits in the row labelled `Fri Sep 25 ... 17:00`. Days without a stream are rows of zeros.
- The Content export holds only **15 posts**, in both the 28-day and 365-day windows. It has lifetime totals only: no saves, watch time, completion or follows.
- Overview has no follower column. Net follows come only from FollowerHistory.

## 2. Official APIs

### Confirmed by docs

| API | Fields for our own posts | Account and approval | Limits | Source |
|---|---|---|---|---|
| **Display API** (`/v2/video/list/`, `/v2/video/query/`, `/v2/user/info/`) | `view_count`, `like_count`, `comment_count`, `share_count`, `create_time`, `duration`. Account: `follower_count`, `likes_count`, `video_count`. **No saves, watch time, completion, profile visits or follows per post.** | Scopes `video.list` and `user.info.stats`. Production review: "Apps must not be for private or personal use", and review "may take several days to two weeks". Sandbox: up to 10 target users, which must be accounts you own. | 600 requests/min per endpoint. Access token 2 h, refresh token 180 days, rotating. | [video object](https://developers.tiktok.com/doc/tiktok-api-v2-video-object), [video list](https://developers.tiktok.com/doc/tiktok-api-v2-video-list), [user info](https://developers.tiktok.com/doc/tiktok-api-v2-get-user-info), [scopes](https://developers.tiktok.com/doc/tiktok-api-scopes), [app review](https://developers.tiktok.com/doc/app-review-guidelines), [FAQ](https://developers.tiktok.com/docs/en/getting-started-faq), [sandbox](https://developers.tiktok.com/doc/add-a-sandbox), [rate limit](https://developers.tiktok.com/doc/tiktok-api-v2-rate-limit), [tokens](https://developers.tiktok.com/doc/oauth-user-access-token-management) |
| **Accounts API**, TikTok API for Business (`/business/video/list/`) | `video_views`, `likes`, `comments`, `shares`, `favorites`, `reach`. With `video.insights`: `average_time_watched`, `total_time_watched`, `full_video_watched_rate`, `new_followers`, `video_view_retention`, `impression_sources`, `audience_*`. `profile_views` per post needs Advanced Access. | Developer needs a **company-domain email and company website**: "we are unable to onboard personal accounts or individual developers". Profile review takes 3 business days. The Accounts API Access Application Form has been required since 2026-03-20, then app review takes 2 to 3 business days. Advanced Access comes from linking the account to TikTok for Business or a Business Center. | 40 requests/min per account per endpoint. Access token 1 day, refresh token 1 year. Metrics lag **24 to 48 h**. Post data stops updating 365 days after publish. | [post data](https://business-api.tiktok.com/portal/docs/get-post-data-of-a-tiktok-account/v1.3), [overview](https://business-api.tiktok.com/portal/docs/accounts-api-overview/v1.3), [register](https://business-api.tiktok.com/portal/docs/register-as-a-developer/v1.3), [create app](https://business-api.tiktok.com/portal/docs/create-a-developer-app/v1.3), [latency](https://business-api.tiktok.com/portal/docs/accounts-insights-data-latency/v1.3), [rate limits](https://business-api.tiktok.com/portal/docs/accounts-api-rate-limits/v1.3), [auth](https://business-api.tiktok.com/portal/docs/accounts-api-authentication/v1.3), [entitlements](https://ads.tiktok.com/help/article/about-tiktok-account-entitlements) |
| **Research API** | Not available to us. It is for academics only: "independent of commercial interests". Counts can take up to 10 days to update. | Not eligible | 1,000 requests/day | [product](https://developers.tiktok.com/products/research-api/), [FAQ](https://developers.tiktok.com/doc/research-api-faq) |
| **Data Portability API** | The Posts category has received likes, but no views or watch time | Not available in sandbox | n/a | [data types](https://developers.tiktok.com/docs/en/data-portability-data-types) |

### Inferred

- A Display API app kept in sandbox could poll our own account indefinitely without a production review. The docs allow owned accounts in sandbox, but they say nothing about long-term use.
- Darrell's consulting LLC might meet the Accounts API's company-developer rule. That depends on TikTok accepting the domain and on the access form being approved; neither is guaranteed.

## 3. Studio export

| Item | Confirmed by docs | Source |
|---|---|---|
| Where | tiktok.com/analytics, then **Download Data**. Desktop web only. Business accounts use the Business Suite analytics instead. | [FAQ](https://www.tiktok.com/support/faq_detail?id=7133059126174718465) |
| Windows | 7, 28, 60 or 365 days, or a custom range. Each download covers up to 365 days. Web data goes back to 2022-07-17. | [Creator Academy](https://www.tiktok.com/creator-academy/en/article/tool-analytics-intro) |
| Tabs | Overview, Content (top posts plus post detail), Viewers, Followers, LIVE | same; [FAQ](https://www.tiktok.com/support/faq_detail?id=7581820705491229240) |
| Timing | Data is in UTC and takes about 1 to 2 days to update. Only posts made after Analytics was turned on are covered. | [FAQ](https://www.tiktok.com/support/faq_detail?id=7133059126174702081) |
| Format, columns, granularity | **Not documented.** What we have observed is in section 1. | n/a |

## 4. Check-ins at 24 hours, 72 hours and 7 days

- **Confirmed:** Accounts API post metrics are "aggregated over the lifetime of the video", with a 24 to 48 hour lag ([post data](https://business-api.tiktok.com/portal/docs/get-post-data-of-a-tiktok-account/v1.3)). Display API counts are current running totals ([video object](https://developers.tiktok.com/doc/tiktok-api-v2-video-object)). Neither documents a daily series per post.
- **Observed:** the Content export holds lifetime totals at download time (section 1).
- **Inferred:** a Check-in only exists if we read a running total near the 24 h, 72 h or 7 d mark and store it with its read time.
  - Display API: can be polled on schedule. Its latency is undocumented.
  - Accounts API: the lag means a true 24 h reading is not possible.
  - Studio by hand: what the 24 h, 72 h and 7 d readings are taken from today.

## 5. Account totals for a stated window

| Route | Views | Profile visits | Net follows | Window | Source |
|---|---|---|---|---|---|
| Accounts API `/business/get/` | `video_views` per day (includes paid views) | `profile_views` per day | `followers_count` per day. Net daily figures need Advanced Access. | `start_date`/`end_date` in UTC, **60-day maximum look-back** | [profile data](https://business-api.tiktok.com/portal/docs/get-profile-data-of-a-tiktok-account/v1.3) |
| Display API | none | none | Current `follower_count` only | none | [user info](https://developers.tiktok.com/doc/tiktok-api-v2-get-user-info) |
| Studio export (observed) | Overview, Video Views per day | Overview, Profile Views per day | FollowerHistory, Difference per day | Up to 365 days | local `tiktok-overview-365d.csv`, `tiktok-FollowerHistory.csv` |

## 6. LIVE sessions

- **Confirmed:** no LIVE endpoint exists in the Accounts API reference. The only LIVE-related scope, `smb.creator_data.read`, has no endpoint doc ([scopes](https://developers.tiktok.com/doc/tiktok-api-scopes)).
- **Confirmed:** LIVE analytics shows these, over a 7 to 60 day range ([LIVE Studio help](https://www.tiktok.com/live/studio/help/article/Track-your-performance-and-grow/Analyze-your-performance-and-understand-viewers?lang=en), [LIVE Center 101](https://www.tiktok.com/live/creators/en-US/article/tiktok-live-center-101_en-US)):
  - views and unique viewers
  - average watch time
  - peak and average concurrent viewers
  - new followers and viewers who commented
  - likes, shares, Diamonds and gifters
- **Observed:** the Studio LIVE export downloads as daily rows covering 60 days, in four CSVs that hold every field we need (section 1). Our per-session table is built by hand from it or from LIVE Center.
- **Inferred:** with at most one stream a day, a non-zero daily row equals one session. Two streams on one day would merge into one row.

## 7. Terms on automated collection (confirmed)

| Terms | Passage | Source |
|---|---|---|
| US Terms of Service (2026-07-15) | You may not "scrape, crawl, export or otherwise extract any data or content in any form, for any purpose" by automated means, unless "approved in writing by TikTok USDS Joint Venture". There is no exception for your own account. | [US ToS](https://www.tiktok.com/legal/page/us/terms-of-service/en) |
| Rest-of-world Terms of Service (2025-12-01) | Bans using "automated scripts to collect information from or otherwise interact with the Services" | [ROW ToS](https://www.tiktok.com/legal/page/row/terms-of-service/en) |
| Developer Terms (2025-12-26) | Automated access is allowed only "as described in the TikTok Developer Documentation" | [Developer ToS](https://www.tiktok.com/legal/page/global/tik-tok-developer-terms-of-service/en) |

**Inferred:** the 2026-11-27 capture had a logged-in agent browser click the export buttons and read the Studio tables. That sits in the ToS's "automated means" zone. Clicking Download Data by hand does not.

## Could not determine

- Whether a Creator account, as opposed to Personal, changes what either API returns.
- Whether the 15-post cap in the Content export is fixed, or whether more rows can be selected.
- Display API `view_count` latency.
- Whether Studio's post-detail page shows a daily trend we could read retroactively.
- Whether the Accounts API would accept Darrell's LLC as a company developer, and how long the access form takes.
- Why the LIVE Studio help page ("peak and average concurrent") and the 2022 LIVE Center page ("top viewer count") disagree.

## What this means for the decision

| Ticket bullet | Answer |
|---|---|
| APIs for own post metrics | **Display API:** views, likes, comments and shares, usable in sandbox for our own account with no review. **Accounts API:** every field we use, but it needs a company developer plus an access application, about 1 to 2 weeks of reviews if accepted. **Research API:** not eligible. |
| Studio export | Download Data gives ZIPs of CSVs over 7, 28, 60, 365 days or a custom range. Overview, Followers, Viewers and LIVE come as daily rows. Content has lifetime totals for only 15 posts, with no saves, watch time or follows. |
| 24 h, 72 h and 7 d | Running totals only. Check-ins need a scheduled read stored with its timestamp: Display API polling for views, likes, comments and shares, and Studio by hand for the rest unless the Accounts API is granted. |
| Account totals | The Studio export covers views, profile visits and net follows by day, which we can sum for any window up to 365 days. The Accounts API does the same for up to 60 days. |
| LIVE | No API. The Studio LIVE export (daily, 60 days) holds every field we use, so download it within 60 days of each stream. |
| Terms | Automating the web app, including agent browsers, breaks the ToS. Use the official APIs plus exports downloaded by hand. |

**Suggested shape for version 1:**

1. A Display API sandbox collector for views, likes, comments and shares on a schedule, which gives timed Check-ins.
2. An importer for Studio ZIPs that Darrell downloads by hand: Overview, Followers and LIVE.
3. Manual entry for saves, watch time, completion and follows per post.
4. Applying for the Accounts API as a separate, optional step.

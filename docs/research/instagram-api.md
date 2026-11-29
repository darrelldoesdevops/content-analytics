# Instagram API for our own account

Research for issue #5. Read 2026-11-29. Meta's reference pages show **Graph API v27.0** as the latest version; facts below apply to v27.0 unless a row says otherwise.

## Sources

| Key | Page |
|---|---|
| OV | [Instagram Platform overview](https://developers.facebook.com/docs/instagram-platform/overview) |
| IGL | [Instagram API with Instagram Login](https://developers.facebook.com/docs/instagram-platform/instagram-api-with-instagram-login) |
| BL | [Business Login for Instagram](https://developers.facebook.com/docs/instagram-platform/instagram-api-with-instagram-login/business-login) |
| APP | [Create an app for Instagram](https://developers.facebook.com/docs/instagram-platform/create-an-instagram-app/) |
| MI | [Media insights reference](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights) |
| UI | [Account (user) insights reference](https://developers.facebook.com/docs/instagram-platform/api-reference/instagram-user/insights) |
| IG | [Insights guide](https://developers.facebook.com/docs/instagram-platform/insights) |
| CL | [Instagram Platform changelog](https://developers.facebook.com/docs/instagram-platform/changelog) |
| MED | [IG Media object](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media) |
| UM | [IG User media edge](https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media) |
| USR | [IG User object](https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user) |
| RT | [Refresh access token](https://developers.facebook.com/docs/instagram-platform/reference/refresh_access_token) |
| RL | [Graph API rate limiting](https://developers.facebook.com/docs/graph-api/overview/rate-limiting) |
| H-RE | [Help: View insights on your Instagram reels](https://help.instagram.com/202865988324236) |
| H-DR | [Help: Select a date range for account insights](https://help.instagram.com/1407497629635879/) |
| H-AB | [Business Help: About Instagram insights](https://www.facebook.com/business/help/788388387972460) |
| H-M1 | [Meta Help: Insights with Meta One (export)](https://www.meta.com/help/subscriptions/882345181477896/) |
| H-BS | [Business Help: Insights in Meta Business Suite](https://www.facebook.com/business/help/917147395728365) |

Help-center pages are JavaScript-rendered and were read with Firecrawl; developer pages were read directly.

## 1. Account type, Page, app setup, review

### Confirmed by docs

| Fact | Source |
|---|---|
| Only Instagram **professional** accounts (business or creator) are supported; personal account media is not accessible | [OV](https://developers.facebook.com/docs/instagram-platform/overview), [IG](https://developers.facebook.com/docs/instagram-platform/insights) |
| Two setups: **Instagram Login** (`graph.instagram.com`, Instagram User token, `instagram_business_*` scopes) and **Facebook Login for Business** (`graph.facebook.com`, Facebook User/Page token, `instagram_*` + Page scopes) | [OV](https://developers.facebook.com/docs/instagram-platform/overview) |
| Instagram Login "does not require a Facebook Page to be linked" | [IGL](https://developers.facebook.com/docs/instagram-platform/instagram-api-with-instagram-login) |
| Facebook Login requires the professional account to be connected to a Facebook Page | [OV](https://developers.facebook.com/docs/instagram-platform/overview) |
| Insights via Instagram Login became available 2025-01-21; scopes needed: `instagram_business_basic`, `instagram_business_manage_insights` | [CL](https://developers.facebook.com/docs/instagram-platform/changelog), [MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights) |
| Old `business_*` scope names were deprecated 2025-01-27; use `instagram_business_*` | [IGL](https://developers.facebook.com/docs/instagram-platform/instagram-api-with-instagram-login) |
| App setup: Create App, use case **Other**, app type **Business**, add the Instagram product ("API setup with Instagram login"), add the Instagram account as a tester | [APP](https://developers.facebook.com/docs/instagram-platform/create-an-instagram-app/) |
| The tester account "must be public" | [APP](https://developers.facebook.com/docs/instagram-platform/create-an-instagram-app/) |
| **Standard Access** is the default and covers accounts "you own or manage and have added to your app"; **Advanced Access** (App Review + Business Verification) is only for accounts you do not own or manage | [OV](https://developers.facebook.com/docs/instagram-platform/overview), [BL](https://developers.facebook.com/docs/instagram-platform/instagram-api-with-instagram-login/business-login) |
| The create-app page also says App Review is required "before your app can access live data", and Business Verification is required before publishing the app | [APP](https://developers.facebook.com/docs/instagram-platform/create-an-instagram-app/) |
| Instagram Login setup "cannot access ads or tagging" | [IGL](https://developers.facebook.com/docs/instagram-platform/instagram-api-with-instagram-login) |

### Inferred

- An unpublished (development-mode) Business app with Darrell's own account added as an Instagram tester can read its own insights under Standard Access, with no App Review and no Business Verification. The two "App Review / live data" lines read as applying to publishing the app for other users. Confirm on first token generation.
- Instagram Login is the simpler path: no Page, one token type.

## 2. Per-post insights (Reels and carousels)

Endpoint: `GET /<MEDIA_ID>/insights` ([MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights)). Carousels are media type FEED (`CAROUSEL_ALBUM`). Insights are **not available for the children** of a carousel, only the album as a whole ([MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights)).

### Confirmed by docs (v27.0)

| Ticket metric | API metric | Reels | Carousel / Feed | Account level (UI) | Notes |
|---|---|---|---|---|---|
| Views | `views` | Yes | Yes | `views` (total_value) | "In development". Replaced `plays`/`impressions` |
| Reach | `reach` | Yes | Yes | `reach` | Estimated |
| Likes | `likes` | Yes | Yes | `likes` | Organic only; `total_likes` incl. ads is Facebook Login only |
| Comments | `comments` | Yes | Yes | `comments` | Organic only |
| Shares | `shares` | Yes | Yes | `shares` | |
| Saves | `saved` | Yes | Yes | `saves` | Name differs per level |
| Average watch time | `ig_reels_avg_watch_time` | Yes | No | No | Reels only |
| Total watch time | `ig_reels_video_view_total_time` | Yes | No | No | "In development" |
| Profile visits | `profile_visits` | **No** | Yes | No (`profile_views` removed, see below) | FEED and STORY only |
| Follows | `follows` | **No** | Yes | `follows_and_unfollows` (breakdown `follow_type`) | FEED and STORY only; account metric hidden under 100 followers |
| Profile activity | `profile_activity` (breakdown `action_type`) | No | Yes | `profile_links_taps` | |
| Total interactions | `total_interactions` | Yes | Yes | `total_interactions` | "In development" |
| Reposts | `reposts` | Yes | Yes | `reposts` | Added 2025-12-03 |
| Skip rate | `reels_skip_rate` | Yes | No | No | Added 2025-12-03; estimated |
| Facebook views | `facebook_views`, `crossposted_views` | Yes | `facebook_views` only | No | Added 2025-12-03; `crossposted_views` errors if not shared to Facebook |
| Completion rate | none | No | No | No | No completion metric exists |

Sources: [MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights), [UI](https://developers.facebook.com/docs/instagram-platform/api-reference/instagram-user/insights), [CL](https://developers.facebook.com/docs/instagram-platform/changelog).

Media object fields `like_count`, `comments_count`, `timestamp`, `permalink`, `media_type` are readable with Instagram Login; `caption`, `media_product_type`, `saved_count`, `shares_count` are **Facebook Login only** ([MED](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media)). `like_count` is omitted when the owner hides like counts ([MED](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media)).

The in-app reel screen does show **Follows** per reel ([H-RE](https://help.instagram.com/202865988324236)); the API does not list `follows` for REELS.

### Deprecated metrics (do not build on these)

| Metric | Level | Deprecated | Source |
|---|---|---|---|
| `video_views` | Media | v21.0+; all versions 2025-01-08 | [CL](https://developers.facebook.com/docs/instagram-platform/changelog) |
| `profile_views`, `website_clicks`, `email_contacts`, `phone_call_clicks`, `text_message_clicks`, `get_direction_clicks` | Account | v21.0+; all versions 2025-01-08 | [CL](https://developers.facebook.com/docs/instagram-platform/changelog) |
| `plays`, `clips_replays_count`, `ig_reels_aggregated_all_plays_count` | Media (Reels) | v22.0+; all versions 2025-04-21 | [CL](https://developers.facebook.com/docs/instagram-platform/changelog) |
| `impressions` | Media and account | v22.0+; all versions 2025-04-21. Media created before 2024-07-02 still returns it | [CL](https://developers.facebook.com/docs/instagram-platform/changelog), [MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights) |
| `engagement` | Media | Not in v27.0 metric list (still used in the stale insights guide examples) | [MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights), [IG](https://developers.facebook.com/docs/instagram-platform/insights) |
| `last_14_days`, `last_30_days`, `last_90_days`, `prev_month` timeframes for demographics | Account | v20.0+; all versions 2024-08-19 | [CL](https://developers.facebook.com/docs/instagram-platform/changelog) |

The insights guide ([IG](https://developers.facebook.com/docs/instagram-platform/insights)) still shows `impressions`, `profile_views` and `engagement` in examples. Treat the reference pages and changelog as authoritative.

## 3. Readings at 24h, 72h, 7d and retention

### Confirmed by docs

| Fact | Source |
|---|---|
| Media insights return a running (lifetime) value at the time of the call; no "as of" parameter is documented for media | [MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights) |
| "Data used to calculate metrics can be delayed up to 48 hours" (media and account) | [MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights), [UI](https://developers.facebook.com/docs/instagram-platform/api-reference/instagram-user/insights) |
| Media metrics "stored for up to 2 years" | [MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights) |
| In the app, reel insights are viewable "for up to two years after the reel's original publish date" (reels posted on or after 2021-05-14) | [H-RE](https://help.instagram.com/202865988324236) |
| Missing data returns an empty data set, not `0` | [MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights), [UI](https://developers.facebook.com/docs/instagram-platform/api-reference/instagram-user/insights) |
| Story metrics only last 24 hours (not relevant to Reels/carousels) | [MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights) |
| Insights webhooks are not supported with Instagram Login | [MI](https://developers.facebook.com/docs/instagram-platform/reference/instagram-media/insights) |

### Inferred

- A 24h, 72h or 7d **Observation** has to be taken by calling the API at that moment and storing the value; it cannot be reconstructed later. Missed check-ins are lost (store null).
- The 48-hour delay means a 24h reading may undercount and will not match a later read of the same window. Record the read time with each observation.
- With no webhooks under Instagram Login, collection must be polled on a schedule.

## 4. Account totals for a stated window

### Confirmed by docs

| Fact | Source |
|---|---|
| `GET /<IG_USER_ID>/insights` with `since`/`until` UNIX timestamps (inclusive); omitted, it looks back 24 hours | [UI](https://developers.facebook.com/docs/instagram-platform/api-reference/instagram-user/insights) |
| `metric_type=total_value` returns one total for the window (with breakdowns); `time_series` returns per-day values (only `reach` supports it among current metrics) | [UI](https://developers.facebook.com/docs/instagram-platform/api-reference/instagram-user/insights) |
| Window-able totals: `views`, `reach`, `accounts_engaged`, `total_interactions`, `likes`, `comments`, `shares`, `saves`, `reposts`, `replies`, `follows_and_unfollows`, `profile_links_taps` | [UI](https://developers.facebook.com/docs/instagram-platform/api-reference/instagram-user/insights) |
| `follower_count`, `online_followers` and follower-based metrics are unavailable under 100 followers | [UI](https://developers.facebook.com/docs/instagram-platform/api-reference/instagram-user/insights) |
| Current follower total: `followers_count` field on the IG User object; `media_count` also available | [USR](https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user) |
| `follower_count` metric limited to 30 days of data (v9.0+, all versions 2021-05-09) | [CL](https://developers.facebook.com/docs/instagram-platform/changelog) |
| "User Metrics data is stored for up to 90 days" | [IG](https://developers.facebook.com/docs/instagram-platform/insights) |
| Post catalog: `GET /<IG_USER_ID>/media` returns up to 10K most recent media, supports `since`/`until`, excludes stories | [UM](https://developers.facebook.com/documentation/instagram-platform/instagram-graph-api/reference/ig-user/media) |
| In the app, account insights cover any range in the past 90 days (presets 7/14/30/60/90 days) | [H-DR](https://help.instagram.com/1407497629635879/) |

### Inferred

- Account-level **net follows** for a window = follows minus unfollows from `follows_and_unfollows` (breakdown `follow_type`), only if the account has 100+ followers.
- Account-level **profile visits** are no longer available through the API (since 2025-01-08). Per-post `profile_visits` exists for carousels only.

## 5. Tokens and rate limits

### Confirmed by docs

| Fact | Source |
|---|---|
| Authorization code: 1 hour, single use | [OV](https://developers.facebook.com/docs/instagram-platform/overview), [BL](https://developers.facebook.com/docs/instagram-platform/instagram-api-with-instagram-login/business-login) |
| Short-lived token: 1 hour | [OV](https://developers.facebook.com/docs/instagram-platform/overview) |
| Long-lived token: 60 days. Exchange: `GET graph.instagram.com/access_token?grant_type=ig_exchange_token`, server-side (needs app secret) | [BL](https://developers.facebook.com/docs/instagram-platform/instagram-api-with-instagram-login/business-login) |
| Refresh: `GET graph.instagram.com/refresh_access_token?grant_type=ig_refresh_token`; token must be at least 24 hours old and unexpired; new token valid 60 days from refresh | [RT](https://developers.facebook.com/docs/instagram-platform/reference/refresh_access_token) |
| "Tokens that have not been refreshed in 60 days will expire" and cannot be refreshed | [BL](https://developers.facebook.com/docs/instagram-platform/instagram-api-with-instagram-login/business-login) |
| Rate limit (non-messaging, per app + account pair, rolling 24h): "4800 * Number of Impressions", where impressions = times the account's content appeared on screen in the last 24h | [OV](https://developers.facebook.com/docs/instagram-platform/overview), [RL](https://developers.facebook.com/docs/graph-api/overview/rate-limiting) |
| Usage reported in the `X-Business-Use-Case-Usage` header; throttling error code `80002` | [RL](https://developers.facebook.com/docs/graph-api/overview/rate-limiting) |

### Inferred

- Rate limits are not a concern: even one impression a day allows 4,800 calls, and a collector needs a few calls per post per check-in.
- A scheduled refresh (for example weekly) keeps the token alive indefinitely; if the Mac is off for 60 days, Darrell must re-authorise by hand.

## 6. Manual export fallback

### Confirmed by docs

| Fact | Source |
|---|---|
| In the app: account insights for any range in the past 90 days; per-post "View insights" | [H-DR](https://help.instagram.com/1407497629635879/), [H-AB](https://www.facebook.com/business/help/788388387972460) |
| Per-reel in-app metrics: views, watch time, viewers, average watch time, follows | [H-RE](https://help.instagram.com/202865988324236) |
| **Export to CSV** of content-level insights (reels, posts, stories) and look-back beyond 90 days require a **Meta One** subscription (Advanced, Expert or Max), public eligible accounts only. Export is the share icon on Insights in the Professional dashboard | [H-M1](https://www.meta.com/help/subscriptions/882345181477896/) (updated about 10 weeks before 2026-11-29) |
| Meta Business Suite desktop Insights has a **Content** tab: "A table showing results of individual pieces of content" for an Instagram profile; Overview covers the past 28 days | [H-BS](https://www.facebook.com/business/help/917147395728365) |

### Not confirmed

- Whether Business Suite's Content table has an export/download button for Instagram without Meta One. Third-party guides describe one ("Export data"), but no Meta help page read here says so.

## Could not determine

- Whether App Review is truly skippable for a development-mode app reading only its tester's own insights (docs say both "Standard Access for own accounts" and "App Review before live data"). Needs a real token test.
- A maximum `since`/`until` span for account metrics other than `follower_count` (30 days). The current reference states none.
- Whether account-level retention is 90 days (insights guide) or longer; the reference page does not say.
- Whether `follows` and `profile_visits` will be added for REELS in the API (the app shows follows per reel).
- Whether Darrell's account has 100+ followers (gates `follows_and_unfollows` and demographics).
- Whether "Download your information" (Accounts Center) includes insights. Not researched in depth.
- Meta's API version deprecation schedule for v27.0 (each version lives roughly two years; not checked).

## What this means for the decision

| Ticket bullet | Answer |
|---|---|
| Account type, Page, setup, review | Professional account (creator is fine), public. Use **Instagram Login**: no Facebook Page. Business-type app, own account added as Instagram tester, Standard Access. App Review and Business Verification appear unnecessary for own-account use (inferred; verify). |
| Per-post metrics | Reels: views, reach, likes, comments, shares, saves, average and total watch time, reposts, skip rate. **Not for Reels: follows, profile visits, completion.** Carousels: views, reach, likes, comments, shares, saves, follows, profile visits (album level only). |
| 24h / 72h / 7d readings, retention | Possible only by polling at each check-in; values are cumulative at call time and may lag up to 48h. Media insights kept up to 2 years. |
| Account totals for a window | Yes, via `since`/`until` with `total_value`: views, reach, interactions, follows and unfollows (100+ followers). Account profile visits gone since 2025. Possibly only 90 days back. |
| Tokens and rate limits | 60-day long-lived token, refreshable after 24h; refresh on a schedule. Rate limits are far above need. |
| Manual fallback | In-app viewing (90 days) is free; CSV export from the app needs Meta One. Business Suite Content table exists; its export is unconfirmed. |

# Counting checkout visits without our own traffic

Research for [issue #6](https://github.com/darrelldoesdevops/content-analytics/issues/6). Read on 2026-11-29. Nothing was run against Vercel; local facts come from files only.

Paths below use these short forms:

| Short form | Path |
|---|---|
| `YR` | `~/darrelldoesdevops/youtube-research` |
| `CC` | `YR/context/analytics-data/2026-11-28/checkout-card-correlation` |
| `NP` | `~/darrelldoesdevops/nine-projects-checkout` (different GitHub and Vercel identity, read only) |

## Answer in brief

- Query the window directly: `GET /v1/query/web-analytics/visits/aggregate` with `since=2026-11-23T00:00:00-08:00`, `until=<now>`, `filter=requestPath eq '/'`. It returns `visitors` and `pageviews` for exactly that window, so nothing has to be subtracted.
- Vercel has **no** query-time filter for "me" or by IP. Owner and QA traffic can only be excluded at collection time with `beforeSend`, or labelled with a UTM tag that a query then excludes.
- Visits from 2026-11-23 until an exclusion ships cannot be removed after the fact. They can only be flagged.

## 1. What the API and CLI return

### Confirmed by docs

| Fact | Source |
|---|---|
| Two datasets. **Visits** are automatic page views, with the metrics `pageviews` and `visitors`. **Events** are custom `track()` calls, with the metrics `count` and `visitors`. | [Query guide](https://vercel.com/docs/analytics/web-analytics-api) |
| Endpoints: `visits/count`, `visits/aggregate`, `events/count`, `events/aggregate` under `https://api.vercel.com/v1/query/web-analytics/`. Bearer token; `projectId`, plus `teamId` or `slug` for team projects. | [Query guide](https://vercel.com/docs/analytics/web-analytics-api), [changelog](https://vercel.com/changelog/web-analytics-api) |
| Count endpoints return one total and query production data. Aggregate endpoints group rows and only reach back as far as the plan's reporting window. | [Query guide](https://vercel.com/docs/analytics/web-analytics-api) |
| Aggregate takes `by` (required, up to 2 dimensions, at most one time granularity: hour, day, week, month, year), `since` and `until` (required, both inclusive, "adjusted according to the desired time granularity"), `limit` (1–100, default 10; the rest are grouped into `Others`) and `filter`. | [Aggregate reference](https://vercel.com/docs/rest-api/web-analytics/aggregates-page-views) |
| `by` and `filter` dimensions: `country`, `deviceType`, `environment`, `requestPath`, `referrerHostname`, `osName`, `browserName`, `route`, `utmSource`, `utmMedium`, `utmCampaign`, `utmContent`, `utmTerm`, `flags/<name>`. | [Aggregate reference](https://vercel.com/docs/rest-api/web-analytics/aggregates-page-views) |
| The filter uses OData syntax with `eq`, `ne`, `in`, `and`, `or`, `not` and parentheses. By default it filters to production only. | [Aggregate reference](https://vercel.com/docs/rest-api/web-analytics/aggregates-page-views) |
| `requestPath` is the path without query parameters. | [Query guide](https://vercel.com/docs/analytics/web-analytics-api) |
| A **visitor** is a hash of the incoming request, with no cookie. The hash "is valid for a single day" and then resets, so visitors "can't be tracked between different days". | [Web Analytics overview](https://vercel.com/docs/analytics) |
| A **page view** is every page load. The same visitor viewing the same page again adds more page views. | [Web Analytics overview](https://vercel.com/docs/analytics) |
| Bots are not counted. They are detected from the User-Agent header. | [Web Analytics overview](https://vercel.com/docs/analytics) |
| CLI: `vercel metrics vercel.analytics.page_view.count`, with `--since`, `--until`, `--granularity`, `--query` (KQL, supports `!=` and `NOT`), `--group-by`, `--environment` and `--json`. | [CLI metrics guide](https://vercel.com/docs/analytics/accessing-metrics-with-vercel-cli), [`vercel metrics`](https://vercel.com/docs/cli/metrics) |
| The Vercel MCP server has tools for the same queries (`count_pageviews`, `aggregate_pageviews` and others). | [MCP web analytics tools](https://vercel.com/docs/agent-resources/vercel-mcp/tools/web-analytics) |
| A Web Analytics Drain pushes raw page views (path, referrer, query parameters, environment and more) to your own endpoint. Pro and Enterprise only, priced per GB. | [Drains](https://vercel.com/docs/drains), [analytics drain reference](https://vercel.com/docs/drains/reference/analytics) |
| Dashboard panels export up to 250 rows as CSV. | [Web Analytics overview](https://vercel.com/docs/analytics) |

### Plans, retention and limits (confirmed by docs)

Source: [Limits and pricing](https://vercel.com/docs/analytics/limits-and-pricing).

| | Hobby | Pro | Pro + Web Analytics Plus ($10/mo) | Enterprise |
|---|---|---|---|---|
| Included events | 50,000 a month, shared across all projects | none | n/a | none |
| Extra events | cannot buy | $0.03 per 1K | $0.03 per 1K | custom |
| Reporting window | 1 month | 12 months | 24 months | 24 months |
| UTM parameters | no | no | yes | yes |
| Custom events | no | yes (2 properties) | yes (8) | yes (8) |

- On Hobby, collection pauses after a 3-day grace period once the event limit is passed. The page says both "until the next billing cycle" and "Wait 7 days".
- The reporting window is the time data is *guaranteed* to be stored and viewable. Vercel "may store your data for longer".

### What we have actually observed (local files)

| Observation | Source |
|---|---|
| The 2026-11-28 captures called `visits/aggregate` through `vercel --scope <team> api <endpoint> --raw`, one query per exact 08:00-to-08:00 Pacific window, with `filter=requestPath eq '/'` and `by=requestPath` or `by=utmSource`. | `CC/collect.py` |
| A `by=utmSource` query returned rows for `tiktok`, `youtube`, `skool` and `""`, so this team's API does return UTM breakdowns. | `CC/raw/2026-11-17-post24-utmSource.json` |
| An `until` of `15:59:59Z` came back as `16:00:00.000Z`, so bounds are rounded to the granularity. | `CC/raw/2026-11-17-post24-utmSource.json` |
| A direct 34-day window (2026-10-24 to 2026-11-27) returned 393 visitors and 502 page views, matching the dashboard exactly. | `CC/validation-launch-window.json` |
| Vercel's scope for the checkout is the consulting team, not Darrell's personal identity. | `CC/collect.py` (`SCOPE`), `YR/context/checkout-card-correlation-2026-11-28.md` ("authenticated Nexara CLI") |

## 2. How the checkout collects today (local code)

| Fact | Source |
|---|---|
| The analytics script loads only when `VERCEL_ENV === 'production'`. Preview and local runs send nothing. | `NP/server.js` (`/api/config`, `analyticsEnabled`), `NP/app.js` line 102 |
| The plain `/_vercel/insights/script.js` is loaded with a `window.va('beforeSend', ...)` handler. There is no `@vercel/analytics` package dependency. | `NP/app.js` lines 63–73, `NP/package.json` |
| `beforeSend` drops every event whose path is not `/`. It then rewrites the URL to `/` plus only the `utm_*` parameters from the landing URL, discarding any other query string or hash. | `NP/app.js` lines 17–20 and 65–70; test in `NP/buyer-flow.test.js` around line 103 |
| There is no owner or QA opt-out in the handler. | `NP/app.js` lines 63–73 |
| The confirmation page loads no analytics. | `NP/docs/setup.md` line 102 |
| Web Analytics was enabled "on the included plan" on 2026-10-24. The plan tier is not named. | `NP/docs/setup.md` line 170 |
| The 2026-11-28 analysis states its counts include owner/QA traffic. | `YR/context/checkout-card-correlation-2026-11-28.md` ("Counts include owner/QA traffic") |

## 3. Ways to exclude owner and QA traffic

| Option | When it applies | Status | Source |
|---|---|---|---|
| `beforeSend` returns `null` when `localStorage.getItem('va-disable')` is set. Set it once in each owner or QA browser. | At collection; future visits only | **Confirmed by docs** as the documented opt-out pattern. The key name is our own convention: Vercel's script does not read it. | [Redacting sensitive data](https://vercel.com/docs/analytics/redacting-sensitive-data); script source checked by a research sub-agent: [generic.ts](https://raw.githubusercontent.com/vercel/analytics/main/packages/web/src/generic.ts), [script.js](https://va.vercel-scripts.com/v1/script.js) |
| Run QA only on preview or local builds. | At collection | **Confirmed by code**: the checkout sends no analytics outside production. | `NP/server.js`, `NP/app.js` |
| Automated QA in a headless or webdriver browser. | At collection | **Inferred from script source**: the script exits early when `navigator.webdriver` is set or the user agent says "Headless". Bot filtering by User-Agent is documented. | [script.js](https://va.vercel-scripts.com/v1/script.js) (via the sub-agent), [overview](https://vercel.com/docs/analytics) |
| Tag owner and QA links with `?utm_source=qa`, then query with `utmSource ne 'qa'`. | At query time; covers only tagged visits | **Inferred**. `ne` and `utmSource` filtering are documented, the checkout's `beforeSend` keeps `utm_*` parameters, and this team already gets UTM rows back. Untagged owner visits are still counted. | [Aggregate reference](https://vercel.com/docs/rest-api/web-analytics/aggregates-page-views), `NP/app.js`, `CC/raw/*-utmSource.json` |
| Filter by IP, visitor or "exclude me" in the dashboard or API. | n/a | **Not available.** No such filter or dimension is documented. | [Aggregate reference](https://vercel.com/docs/rest-api/web-analytics/aggregates-page-views), [filtering](https://vercel.com/docs/analytics/filtering) |
| Raw Drain, then drop rows on our side. | At query time, but only for data drained after setup | **Confirmed** to exist, Pro and Enterprise only. It carries no owner marker beyond what the page sends, so it doesn't solve the problem by itself. | [Drains](https://vercel.com/docs/drains/reference/analytics) |

Any change to `beforeSend` is a change to `NP`. That repo has its own identity and needs a PR there (`NP/AGENTS.md`). This research made no change.

## 4. Querying the goal window directly

```bash
curl --get "https://api.vercel.com/v1/query/web-analytics/visits/aggregate" \
  -H "Authorization: Bearer $VERCEL_TOKEN" \
  --data-urlencode "teamId=<team>" --data-urlencode "projectId=<project>" \
  --data-urlencode "since=2026-11-23T00:00:00-08:00" \
  --data-urlencode "until=<now, ISO with offset>" \
  --data-urlencode "by=requestPath" \
  --data-urlencode "filter=requestPath eq '/'"
```

| Point | Status | Source |
|---|---|---|
| One aggregate call over the whole window returns that window's `visitors` and `pageviews`. Nothing is subtracted. | Confirmed by docs, and validated locally on a 34-day window | [Query guide](https://vercel.com/docs/analytics/web-analytics-api), `CC/validation-launch-window.json` |
| Add `by=day` to get a daily series for a chart. Day buckets appear to be UTC midnight (the docs example shows `T00:00:00.000Z`), so query each Pacific day with explicit offset bounds, as `collect.py` does. | Inferred | [Query guide](https://vercel.com/docs/analytics/web-analytics-api), `CC/collect.py` |
| The visitor hash resets daily, so the window's `visitors` is roughly the sum of daily unique visitors. A person who returns on 3 days counts 3 times. | Inferred from the daily reset | [Overview](https://vercel.com/docs/analytics) |
| If the team is on Hobby, aggregate queries stop reaching 2026-11-23 around 2026-12-23. Storing one dated raw response per closed day avoids depending on the window. | Inferred from the 1-month window | [Limits and pricing](https://vercel.com/docs/analytics/limits-and-pricing) |
| Once a QA tag exists, add `and utmSource ne 'qa'` to the filter. | Inferred | [Aggregate reference](https://vercel.com/docs/rest-api/web-analytics/aggregates-page-views) |

## Could not determine

- **Plan tier** of the consulting Vercel team: Hobby, Pro, or Pro with Plus. The docs gate UTM to Plus and Enterprise, yet this team's API returned UTM rows. Either the team has Plus or Enterprise, or the API does not enforce the gate. Checking needs `vercel` access under that identity, which was out of bounds.
- Which plans can use the REST API, CLI and MCP queries. `402` is listed without a description.
- The timezone of `by=day` buckets and of the daily hash reset.
- Whether `visits/count` without `since` reaches past the reporting window.
- API rate limits.
- How much of the traffic since 2026-11-23 is Darrell's or QA's. Nothing in the data can separate it.
- Whether "1,000 visits" means visitors or page views. Earlier work and `docs/decisions-so-far.md` use visitors.

## What this means for the decision

| Ticket bullet | Answer |
|---|---|
| What the API or CLI returns | `visitors` (a daily-reset hash) and `pageviews`, for any `since`/`until` window. Breakdowns by path, referrer host, UTM (gated by plan on paper, but working for this team), country, device, browser and route. Retention is 1, 12 or 24 months depending on plan. Hobby has a 50K events a month cap. Read through the REST API, `vercel metrics`, `vercel api` or MCP. |
| Supported ways to exclude owner and QA traffic | Only at collection time: a `localStorage` opt-out in `beforeSend`, plus QA on preview or headless browsers, which already send nothing. At query time the only lever is a UTM tag such as `utm_source=qa` excluded with `ne`. There is no IP or "me" filter. Either change needs a PR in `nine-projects-checkout` under its own identity. |
| Querying the date window directly | Use one `visits/aggregate` call with `since=2026-11-23T00:00:00-08:00`, `until=now` and `filter=requestPath eq '/'`. Store each dated raw response so the count survives a short reporting window. |
| Recommended for version 1 | Count **visitors** on `/` from 2026-11-23 with a direct window query. Store each closed Pacific day's raw response. Show the as-of date and a flag saying "includes owner/QA before <exclusion ship date>". Never subtract an estimate. Ask Darrell to approve the `va-disable` opt-out and a `utm_source=qa` convention in the checkout repo. |

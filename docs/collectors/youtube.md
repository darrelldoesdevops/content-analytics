# YouTube collector

Reads Darrell's channel by the YouTube Data, Analytics and Reporting APIs: uploads and their type, polls for due Check-ins, daily history, account totals, and the daily reach files (thumbnail impressions and click-through by traffic source). Code: `internal/youtube`; registered for `ca pass` by `cmd/ca/youtube.go`.

| What | Detail |
|---|---|
| Needs | `client_secret*.json` (the OAuth client) and `.yt-token.json` beside `data/`, both ignored |
| Sign in | Copy both from the content creation repo, or sign in with its `scripts/yt-auth.mjs`; each pass trades the refresh token for a new access token and writes it back to `.yt-token.json` |
| Joins the pass | Only when a `client_secret*.json` sits beside `data/` |
| Skipped when | Google refuses the token, or `.yt-token.json` is missing or holds no refresh token: `log in to YouTube again` |
| Reach report | The first pass creates one Reporting API job for `channel_reach_combined_a1`, named `content-analytics reach`: the collector's only write to Google. Google makes the first daily file within about 2 days and backfills the 30 days before the job. Each pass downloads only files the store does not keep yet. Google deletes files after 60 days, so a pass gap longer than that loses those days for good. |
| Click-through scale | Google says `video_thumbnail_impressions_ctr` is clicks divided by impressions but not whether 0-1 or 0-100; the store keeps it as given and takes it as 0-1 for `thumbnail_ctr_percent` and `youtube_reach_by_source`. The first real run must confirm the scale and the date format. |
| Verification build | `ca pass --youtube DIR` runs it signed in with made-up credentials against a made-up Google (`internal/fakeyoutube`), for example `testdata/pass/youtube`; `testdata/pass/youtube-revoked` refuses the token; `testdata/pass/youtube-reach` serves reach files |
| Verify feature | [youtube.md](../../.agents/skills/verify-content-analytics/features/youtube.md) |

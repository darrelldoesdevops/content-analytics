# YouTube collector

Reads Darrell's channel by the YouTube Data and Analytics APIs: uploads and their type, polls for due Check-ins, daily history and account totals, and a live Post's peak and average concurrent viewers as of its 7d and 28d Check-ins, from the per-minute [Concurrent viewers (for livestreams)](https://developers.google.com/youtube/analytics/channel_reports) report. The average is the mean of the per-minute averages, not YouTube's whole-stream average: asked without `livestreamPosition`, Google answers HTTP 500. Code: `internal/youtube`; registered for `ca pass` by `cmd/ca/youtube.go`.

| What | Detail |
|---|---|
| Needs | `client_secret*.json` (the OAuth client) and `.yt-token.json` in the credential folder, both ignored. `ca pass --credentials DIR` names that folder; by default it is the folder holding `data/` |
| Sign in | Copy both from the content creation repo, or sign in with its `scripts/yt-auth.mjs`; each pass trades the refresh token for a new access token and writes it back to `.yt-token.json` in the credential folder |
| Joins the pass | Only when a `client_secret*.json` sits in the credential folder |
| Skipped when | Google refuses the token, or `.yt-token.json` is missing or holds no refresh token: `log in to YouTube again`. A credential folder `ca` cannot list, or one with two client files, skips it with `failed:` and the reason |
| Verification build | `ca pass --youtube DIR` runs it signed in with made-up credentials against a made-up Google (`internal/fakeyoutube`), for example `testdata/pass/youtube`; `testdata/pass/youtube-revoked` refuses the token |
| Real read-only run | `ca pass --credentials <repo root> --no-push --data <scratch folder>`: the refreshed token goes back to the repo root, and no token lands in scratch |
| Verify feature | [youtube.md](../../.agents/skills/verify-content-analytics/features/youtube.md) |

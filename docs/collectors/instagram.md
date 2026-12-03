# Instagram collector

Reads the creator account's Reels and account totals through the Instagram API with Unified Login (`graph.facebook.com`). Code: `internal/instagram`; registered for `ca pass` by `cmd/ca/instagram.go`.

| What | Detail |
|---|---|
| Needs | `.ig-token.json` in the credential folder, ignored by git there: `ca pass --credentials DIR`, by default the repo root beside `data/`. It holds `{"access_token": "...", "expires_at": "..."}`, `expires_at` only when the token expires |
| Sign in | Generate a Business Integration System User token in the App Dashboard (Unified Login configuration set to never expire) and save it as `.ig-token.json`; `ca` only reads it, never refreshes it |
| Joins the pass | Only when `.ig-token.json` exists |
| Skipped when | Instagram refuses the token or ends the session, or `expires_at` has passed: `log in to Instagram again` |
| Verification build | `ca pass --instagram-fake DIR` points it at a made-up Instagram API (`internal/fake/instagramapi`), for example `testdata/instagram/api`; the token file is still read from the credential folder |
| Verify feature | [instagram.md](../../.agents/skills/verify-content-analytics/features/instagram.md) |

# Checkout collector

Reads Vercel Web Analytics of the checkout page's production deployments into `checkout_reads`. Code: `internal/checkout`; registered for `ca pass` by `cmd/ca/checkout.go`.

| What | Detail |
|---|---|
| Needs | `.env` at the repo root (ignored) with `VERCEL_TEAM_ID` and `VERCEL_PROJECT_ID`; copy `.env.example`. Optional: `VERCEL_SCOPE` (the team's slug for `--scope`), `VERCEL_CLI` (the CLI to run) |
| Sign in | `vercel login` once; `ca` holds no Vercel token and asks through the CLI's own login |
| How it runs | `vercel api --scope <team>` from `VERCEL_CLI`, else `/opt/homebrew/bin/vercel`, else `vercel` on `PATH`, with stdin closed, `CI=1`, no AI-agent markers and a 60-second limit, so the CLI never starts a sign-in; one that prompts anyway is killed |
| Skipped when | No `.env`, no CLI, or a CLI that is signed out, prompts for a sign-in, or whose login Vercel refuses; the reason says `run vercel login` |
| Archived | Only the JSON body the CLI prints, never its stderr |
| Verification build | `ca pass --checkout-fake DIR` runs it over a made-up Vercel CLI, for example `testdata/checkout/vercel`; it never reads `.env` |
| Verify feature | [checkout.md](../../.agents/skills/verify-content-analytics/features/checkout.md) |

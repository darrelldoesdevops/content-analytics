# AGENTS.md

Routing only. Words follow `GLOSSARY.md`. Rules and what enforces each are in `docs/rules.md`.

## Where things live

| Path | What |
|---|---|
| `CONTEXT.md` | The Daily pass on one screen: stages and each stage's check |
| `GLOSSARY.md` | Domain words, and the words to avoid |
| `justfile` | `just check` and `just setup` |
| `cmd/ca/` | The one binary: `pass`, `rebuild`, `serve` |
| `internal/` | One package per source (youtube, tiktok, instagram, checkout), plus store and page |
| `testdata/` | Made-up data and fixtures; never real tokens or numbers |
| `data/` | Clone of the private `content-analytics-data` repo, made by `just setup`; its `CONTEXT.md` says who writes each folder |
| `docs/rules.md` | The rule-to-enforcer table |
| `docs/agents/issue-tracker.md` | Issues, the map and research branches on GitHub |
| `docs/decisions-so-far.md` | Seed decisions carried over from the content creation repo |
| `.agents/skills/` | Skills; `.claude/skills/` symlinks to them |

## Checks

- `just check` is the one check command. CI runs the same command on every pull request and push to `main`.
- Run `just check` before every commit.
- A pull request's `## Verification` holds the `just check` line plus, for each changed feature, the commands run against `testdata/` and their trimmed output (the verify skill's journeys).
- Over about 400 changed lines, a pull request also has `## Where to look` (files grouped by area, most important first) and `## Decisions made here` (choices Darrell might disagree with).
- Agent worktrees have no `data/`. Work and show evidence against `testdata/`, never real numbers.

## Never change without Darrell

`.github/protected-paths.txt` maps these to paths. A pull request touching one gets the `needs-darrell` label.

- The checks: lint config, the `justfile` check recipe, `.github/workflows/`, `.github/protected-paths.txt`, and assertions in existing tests. New tests are fine.
- `AGENTS.md`, `CLAUDE.md` and `docs/rules.md`.
- Credentials and browser-session handling, including the credential lines in `.gitignore`.
- The decision page's look.
- Removing or redefining a contract table.
- The JEV question bank.

## Never

- Merge a pull request or push to `main`. Darrell merges.
- Start build work from a schedule. Pick up `ready-for-agent` issues only in a session Darrell has open; see `docs/agents/issue-tracker.md`.
- Commit credentials, the Chrome profile or `data/`.

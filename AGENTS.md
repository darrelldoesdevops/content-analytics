# AGENTS.md

Routing only. Words follow `GLOSSARY.md`. Rules and what enforces each are in `docs/rules.md`.

## Where things live

| Path | What |
|---|---|
| `CONTEXT.md` | The Daily pass on one screen: stages and each stage's check |
| `GLOSSARY.md` | Domain words, and the words to avoid |
| `justfile` | `just check` and `just setup` |
| `cmd/ca/` | The one binary; `ca help` lists its commands |
| `internal/` | The packages; the layer table in `internal/lint/layers_test.go` names each and what it may import |
| `testdata/` | Made-up data and fixtures; never real tokens or numbers |
| `data/` | Clone of the private `content-analytics-data` repo, made by `just setup`; its `CONTEXT.md` says who writes each folder |
| `docs/rules.md` | The rule-to-enforcer table, and what only Darrell approves |
| `docs/agents/issue-tracker.md` | Issues, the map and research branches on GitHub |
| `docs/agents/factory.md` | Build work from issue to merge: each stage, the pstack skill that runs it, its check |
| [Map issue #1](https://github.com/darrelldoesdevops/content-analytics/issues/1) | Every decision so far, one line each, linked to its ticket |
| `.agents/skills/` | Skills; `.claude/skills/` symlinks to them |

## Checks

`just check` is the one check command. When to run it: `docs/agents/factory.md`. What it enforces: `docs/rules.md`.

## Never change without Darrell

The list and how a pull request gets flagged: `docs/rules.md`, under "What only Darrell approves".

## Never

What agents never do (merge, start work on a schedule, commit secrets): `docs/agents/factory.md`, under "Never".

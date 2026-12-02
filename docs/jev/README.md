# JEV question bank

`questions.json` holds the questions JEV answers about a pull request: the decision page's text (`PAGE-*`) and whether the pull request does one thing (`PR-001`, every path). JEV never judges the page's look. Changing this folder needs Darrell.

| Field | Meaning |
|---|---|
| `id` | Stable ID; never reused for a different property |
| `version` | Bumped on any wording or path change; part of the cache key |
| `property` | The one property the question checks |
| `paths` | Git-style globs (`**` crosses folders). A pull request gets every question whose paths its diff touches |
| `criteria` | Always `conforms`, `violation`, `not_applicable`, `insufficient_context` |
| `blocking` | `true` only for `PR-001` (Darrell, 2026-12-01, waiving #17's bar for it alone); every other question is a comment |

## Running

| Where | Command | Key from |
|---|---|---|
| Locally | `git diff origin/main...HEAD \| go run ./tools/jev --diff /dev/stdin` | `TYPESAFE_API_KEY` in the ignored `.env`; a tracked or non-ignored `.env` is refused |
| Pull request | `.github/workflows/jev.yml` posts one collapsed comment; the `answer` check fails only on a block | Repository secret `TYPESAFE_API_KEY` |

One request per pull request goes to `jev-latest`: the diff of files matching an applicable question as state, with `GLOSSARY.md` as reference, and every applicable question. Since `PR-001` applies to every path, only an empty diff sends nothing. A diff over 60,000 bytes (about 20k tokens; JEV allows 32k for the state plus one question) is sent as a summary: every file with its lines added and removed, then each file's hunks cut to an equal share; the comment says so. A secret-pattern scan runs first and refuses to send on a hit. Answers are cached in `_work/jev/` by hash of evidence, question versions and model version, for at most 24 hours so a moved `jev-latest` is picked up daily; the versioned `model` is stored beside each answer. The key goes only to `https://api.typesafe.ai` (or loopback, for tests).

## Blocking

| Case | `answer` check |
|---|---|
| A blocking question is asked 3 times in the one request; 2 or 3 answers are `violation` | Fails |
| 0 or 1 `violation`; `not_applicable` and `insufficient_context` never count | Passes |
| The pull request has the `jev-override` label (Darrell sets it, then re-runs the check) | Passes; the comment says it was overridden, to count as a possible false block |
| No key, or JEV errors | Passes with a warning; the comment gives the reason |

Locally, without `--comment`, a block fails the command so the writing agent sees it.

## How Darrell's review becomes the label

The answer comment stays collapsed so it does not anchor the review. After Darrell reviews, the agent records one label per question answered on that pull request:

| Darrell's review | Label |
|---|---|
| Requests a change on that question's property | `violation` |
| Approves without asking for a change on that property | `conforms` |

A question earns a blocking role only by the bar in [Which questions JEV answers here](https://github.com/darrelldoesdevops/content-analytics/issues/17); until then every answer is a comment. `PR-001` is the one exception; each `jev-override` on it is a possible false block.

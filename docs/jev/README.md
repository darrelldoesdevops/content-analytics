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
| `needs_purpose` | `true` when the question reads the pull request's stated purpose; with none, the check fails |

## Running

| Where | Command | Key from |
|---|---|---|
| Locally | `git diff origin/main...HEAD \| go run ./tools/jev --diff /dev/stdin --title "TITLE" --body BODY.md` | `TYPESAFE_API_KEY` in the ignored `.env`; a tracked or non-ignored `.env` is refused |
| Pull request | `.github/workflows/jev.yml` passes the title and body, and posts one collapsed comment; the `answer` check fails only on a block | Repository secret `TYPESAFE_API_KEY` |

One request per pull request goes to `jev-latest` for the advisory questions: the diff of files matching an applicable question as state, with `GLOSSARY.md` as reference, and every applicable advisory question. Each blocking question gets 3 more requests of its own, never cached, so the 3 answers are separate judgments. Since `PR-001` applies to every path, only an empty diff, or no stated purpose with no page change, sends nothing. A diff over 60,000 bytes (about 20k tokens; JEV allows 32k for the state plus one question) is sent as a summary: every file with its lines added and removed, then each file's hunks cut to an equal share; the comment says so. A secret-pattern scan runs first; a hit sends nothing and fails the check with `possible secret in the diff: <file>:<line> (<pattern>)`, never the matched text. Answers are cached in `_work/jev/` by hash of evidence, question versions and model version, for at most 24 hours so a moved `jev-latest` is picked up daily; the versioned `model` is stored beside each answer. The key goes only to `https://api.typesafe.ai` (or loopback, for tests).

## Blocking

| Case | `answer` check |
|---|---|
| A blocking question is asked in 3 separate requests; 2 or 3 answers are `violation` with confidence 0.6 or more. A `violation` with no confidence counts as 0.6 or more | Fails |
| 2 or 3 answers are `violation`, but fewer than 2 of them have confidence 0.6 or more | Passes; the comment says "possible violation" with the table |
| 0 or 1 `violation`; `not_applicable` and `insufficient_context` never count | Passes |
| The pull request has the `jev-override` label (Darrell sets it, then re-runs the check) | Passes; the comment says it was overridden, to count as a possible false block |
| New commits arrive, or the pull request is reopened, while `jev-override` is set | The next run removes the label and the comment says so; it must be set again |
| No key, or JEV errors | Passes with a warning; the comment gives the reason |
| A possible secret, a broken question bank, or the tool fails to build or run | Fails |

Locally, without `--comment`, a block fails the command so the writing agent sees it; a possible violation is printed and passes. The comment and the local output show each answer's confidence cut, not rounded, to 2 decimals, so 0.599 shows as 0.59, never 0.60. For a blocking question both show all 3 confidences, and say how a missing one counts.

Why 0.6 (Darrell, 2026-12-03, #115): #110 and #106 each failed on `violation` answers with confidence under 0.5, and both looked like one thing to the lead agent. `PR-001` v2 (#136) reads the stated purpose and gives both `conforms`. In its bench, one unrelated line got `violation` near 0.5, so on a real pull request that is a possible violation, not a block.

## How Darrell's review becomes the label

The answer comment stays collapsed so it does not anchor the review. After Darrell reviews, the agent records one label per question answered on that pull request:

| Darrell's review | Label |
|---|---|
| Requests a change on that question's property | `violation` |
| Approves without asking for a change on that property | `conforms` |

A question earns a blocking role only by the bar in [Which questions JEV answers here](https://github.com/darrelldoesdevops/content-analytics/issues/17); until then every answer is a comment. `PR-001` is the one exception; each `jev-override` on it is a possible false block.

## Stated purpose

`PR-001` asks whether every change serves the pull request's stated purpose: its title, then its `## Why` section without what GitHub hides outside code: comments, `<?...?>`, `<!DOCTYPE ...>`, `<![CDATA[...]]>` and `[//]: # (...)` lines. Why ends at the next `## ` heading outside fenced blocks and `<details>`, as the `pr-body` check reads it. JEV gets it as `state.purpose`, beside the diff, cut at 4,000 bytes. The `jev` workflow also runs when the title or body is edited, and an edit can cancel the run for new commits. So every run keeps `jev-override` only when it was set after the head commit became the head: the latest `jev opened`, `jev synchronize` or `jev reopened` run for it, named by the workflow's `run-name` (`tools/jev/override.sh`).

| Body | `PR-001` |
|---|---|
| `## Why` holds text | Asked 3 times, as under Blocking |
| No purpose can be read: no `## Why`, only the hint, or text the JEV code does not read as Why | Fails the check, and the comment says so; it is never skipped. The `pr-body` check refuses a `## Why` with fewer than 3 words, so an honest pull request does not reach this |

## Bench

`tools/jev/bench/cases.json` holds pull requests with the answer `PR-001` must give: real ones that conform, glued pairs and real ones with one small unrelated hunk that violate. Each diff is pinned to commit SHAs, so no diff is committed; a `jev-bench/prN` tag keeps each pinned pull request head reachable after a rebase. The `jev-bench` workflow runs when `docs/jev/`, `internal/jev/` or `tools/jev/` change. It asks `PR-001` about each case 3 times and writes a table to the run summary with every wrong answer listed. A case passes with 2 of 3 right answers at any confidence; the job fails when any case does not, or gets fewer than 3 answers. The real check also needs confidence 0.6 or more to block, so a `violation` case that passes here near 0.5 confidence is only a possible violation on a real pull request. The table shows each confidence, so that case is visible.

| Where | Command |
|---|---|
| Write the diffs | `tools/jev/bench/diffs.sh tools/jev/bench/cases.json DIR` |
| Ask (needs the key in the environment) | `go run ./tools/jev/bench --diffs DIR` |

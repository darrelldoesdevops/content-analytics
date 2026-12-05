# The factory loop

How build work goes from an issue to a merge, and which pstack skill runs each stage. `CONTEXT.md` is the product (the Daily pass). This file is the factory that builds it. Rules and their enforcers stay in [`docs/rules.md`](../rules.md); this file links to them.

The loop's status lives in GitHub issues, labels and checks, not in files. This breaks ICM's "status lives on disk" on purpose. Up to 4 worktrees run at once, and a file in one is invisible to the others. GitHub is one view that every agent and Darrell share.

## Picking up work

- Build issues carry `ready-for-agent` and are not Wayfinder tickets.
- Inside a session Darrell has open, the agent starts every unblocked `ready-for-agent` issue without asking: at most 4 at a time, each in its own worktree. It starts newly unblocked issues as pull requests merge.
- Nothing picks up work on a schedule: no launchd job, `/loop` or headless `claude -p` or `codex exec` starts build work until Darrell decides to allow it.
- Agents merge a pull request that meets the merge bar below; Darrell merges the rest. Issues that need his judgment (the page's look, Label approval, JEV wording) come to him as questions, not as approvals to start.
- Agent worktrees have no `data/`. Work and show evidence against `testdata/`, never real numbers.

## Never

- Push to `main`, or merge a pull request that misses the merge bar.
- Start build work from a schedule (see Picking up work).
- Commit credentials, the Chrome profile or `data/` (the first row of [`docs/rules.md`](../rules.md)).

## Who can run a skill

Most pstack skills are user-invoked only (`disable-model-invocation: true`). An agent can't call those itself. For each one, Darrell types the command, or the lead agent briefs a fresh agent with the skill's `SKILL.md` path.

| Agent calls it itself | User-invoked only |
|---|---|
| `verify-content-analytics`, `read-browser-numbers` | `correct`, `interrogate`, `blast-radius`, `ketchup`, `reflect`, `maintain-verification-skill`, `tdd`, `poteto-mode`, `show-me-your-work`, `swarm`, `arena` |

## Stages

One issue runs the stages in order. Nothing moves on until the stage's check passes.

| # | Stage | Run by (skill or command) | Reads | Writes | Check |
|---|---|---|---|---|---|
| 1 | Queue | Darrell, or an agent drafting for him; Wayfinder answers go through the map first | The map issue, [`issue-tracker.md`](issue-tracker.md) | An issue labelled `ready-for-agent` | The issue asks for one thing. If it could ship as two pull requests, split it ([JEV `PR-001`](../rules.md)). |
| 2 | Claim | The lead agent, inside a session Darrell has open (see Picking up work) | The issue, `AGENTS.md`, `GLOSSARY.md` | Issue assigned to `DarrellTang`; a worktree branched from `origin/main` | `gh auth status` shows `DarrellTang` active. At most 4 issues run at once. |
| 3 | Build | The lead agent follows `.agents/skills/poteto-mode/playbooks/feature.md` or `bug-fix.md`. Test first per `.agents/skills/tdd/SKILL.md`. Competing shapes: brief agents with `.agents/skills/arena/SKILL.md`. Parallel slices: `.agents/skills/swarm/SKILL.md`. Unattended runs keep a trail per `.agents/skills/show-me-your-work/SKILL.md` | The issue, the code it names, `testdata/` | Small commits on the branch | `just check` passes before every commit. Its one-line result goes under `## Verification`. It makes its own TMPDIR and deletes it when it ends, pass, fail or Ctrl-C, so run it as is: do not set TMPDIR for it. |
| 4 | Verify | The agent runs the `verify-content-analytics` skill. A collector also gets a real read-only run | `.agents/skills/verify-content-analytics/` and its feature map, `testdata/` | Commands and trimmed output for the pull request's `## Verification`; a feature-map update when a feature changes | The output shows the changed feature working, not only `just check`. |
| 5 | Open | The lead agent follows `.agents/skills/poteto-mode/playbooks/opening-a-pr.md` with `.github/pull_request_template.md`, but opens it as a draft (see Drafts below) | The branch, rebased on `origin/main` | One pull request with `Closes #N` | Marked ready once, then `gh pr checks` passes: `check-on-main` (`just check` on the pull request merged into `main`), `pr-body` (plain language) and JEV `answer` (one thing). |
| 6 | Review | Darrell types `/interrogate <PR>`, or the lead agent briefs a fresh agent with `.agents/skills/interrogate/SKILL.md`. Shared code changed: add `/blast-radius` the same way | The diff, the issue, the pull request body | Verified findings as a pull request comment; fixes pushed to the branch | The review reports no verified findings that block. Fixes go back through stages 3 to 5. |
| 7 | Merge | The lead agent, when the merge bar holds ([decision #78](https://github.com/darrelldoesdevops/content-analytics/issues/78), started 2026-12-02); otherwise Darrell, who decides from the body's `## For Darrell` section, not the code ([#128](https://github.com/darrelldoesdevops/content-analytics/issues/128)) | The checks, the review, the labels; for Darrell, `## For Darrell` | A squash merge on `main` | The merge bar below. A `needs-darrell` pull request passes `pr-body` only with `## For Darrell` and its three parts: what changes for Darrell, what could go wrong, how we would notice. |
| 8 | Main green | The lead agent | The `check` run on the merge commit | Nothing; a red run stops the loop | `gh run list --workflow check.yml --branch main --limit 1` shows success before the next merge. |

Shared code means a package other packages import, `internal/store/schema.go`, a migration, or `cmd/ca/main.go`.

## Drafts

Pull request checks skip drafts, so a draft spends no GitHub Actions minutes.

- Open the pull request as a draft: `gh pr create --draft`. This replaces "open ready" in `.agents/skills/poteto-mode/worker.md` and in the opening playbook.
- Push as often as the work needs while it is a draft.
- Mark it ready once, after `just check` passes locally on the final commit: `gh pr ready <N>`. That one event runs every check.
- A push after it is ready runs the checks again, so finish the work before marking it ready.

## The merge bar

From [decision #78](https://github.com/darrelldoesdevops/content-analytics/issues/78). A pull request is ready to merge only when all of these hold:

- The head repo is this repo: `gh pr view <N> --json isCrossRepository` shows `false`. An agent never merges a fork's pull request; Darrell decides it.
- Every check passes: `pr-body`, JEV `answer`, and `check-on-main`. A missing, cancelled or skipped check is not a pass.
- `check-on-main` is the commit status on the head commit (`gh api repos/darrelldoesdevops/content-analytics/commits/<head>/status`), not a check run with that name. It passes only when its state is `success` and its description names the current `main`.
- A push to `main` re-tests no pull request. So just before merging, fetch and compare the 7-character `main` commit the status names with `git rev-parse origin/main | cut -c1-7`. When they differ, run `gh workflow run check-on-main.yml --ref main -f pr=<N>`. Then wait until the status is no longer the old one, and compare the commit again: the old green status stays until the new run sets it pending.
- A fresh-context `/interrogate` review reports no blockers.
- A collector change passed a real read-only run.
- No `darrell:*` label is on it (`contract-additive` alone is fine). Those wait for Darrell, who reads `## For Darrell`.
- After each merge, the next one waits until `main`'s `check` passes. Each merge gets one line to Darrell (what changed, link).
- Auto-merge stops when Darrell says "stop auto-merge", reverts a merged pull request, or a merge breaks the daily pass.

## Any time

| When | Run by | Writes |
|---|---|---|
| Darrell corrects a mistake agents repeat | Darrell types `/correct` | A check that fails on the mistake, and a row in [`docs/rules.md`](../rules.md) |
| Darrell wants to know what changed and what waits on him | Darrell types `/ketchup` | A reply listing each item waiting on him |
| A session ends | Darrell types `/reflect` | Edits to existing skills from the session's lessons |
| An agent resumes another session's work | The lead agent follows `.agents/skills/poteto-mode/playbooks/session-pickup.md` | The resume point, then the routed playbook |
| The verify skill drifts from the code | Darrell types `/maintain-verification-skill` | At most one pull request of proven corrections |
| Browser-only numbers are due | `read-browser-numbers`; see [`CONTEXT.md`](../../CONTEXT.md) | Typed reads through `ca read` |

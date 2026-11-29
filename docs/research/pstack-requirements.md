# pstack requirements for this repo, in Claude Code and Codex

Research for issue #8. Question: what does following pstack closely require in this repo, and which parts work in Claude Code and Codex?

## Sources and how to read this

| Source | Version read |
|---|---|
| Mirror `backnotprop/pstack`, branch `main` | commit `3d02484` (2026-11-29), plugin version `0.15.49` (`plugin.json`) |
| Upstream as the mirror carries it, branch `upstream` | commit `d2e37b1`, "upstream: cursor/plugins/pstack @ 4d5593e" |
| ICM method | `~/.claude/skills/icm-architect/SKILL.md` and `references/{core,forms,system-map}.md` |
| `skills` CLI (the mirror's installer) | `vercel-labs/skills` README, `docs/commands.md`, `docs/agents.md` |

- Paths without a prefix are in the pstack mirror. `file:N` is a line number at `3d02484`.
- **Says** rows quote or paraphrase the file. **Inference** rows are mine and are labelled.
- Nothing was installed or run. The mirror was cloned shallowly and read.

## 1. Mirror versus upstream

`git diff origin/upstream HEAD` shows 94 files changed. Apart from mirror docs and assets, the changes are these:

| Change | Files | Says |
|---|---|---|
| Harness-neutral wording | `poteto-mode/SKILL.md`, 5 playbooks, `setup-pstack`, `automate-me`, `create-`/`maintain-verification-skill`, `interrogate`, `reflect`, `recall`, `swarm`, `arena`, `how`, `ketchup`, `poteto-help`, `show-me-your-work` | "Many skills were Cursor-specific. They've been rewritten to work in any harness." (`README.md:69`) |
| New **Harness** section in poteto-mode | `skills/poteto-mode/SKILL.md:102-112` | Maps `Task`, `poteto-agent`, model settings, transcripts, skill folders, questions and missing tools. Not in upstream. |
| setup-pstack writes per harness | `skills/setup-pstack/SKILL.md:8-14` | Cursor `~/.cursor/rules/pstack-models.mdc`, Claude Code `~/.claude/rules/pstack-models.md`, others `~/.agents/pstack-models.md`. Upstream names only the Cursor file. |
| Codex explicit-only mark | `skills/*/agents/openai.yaml`, `mirror-assets/codex-policy.py` | "Codex ignores the `disable-model-invocation: true` mark ... So each marked skill also gets an `agents/openai.yaml`" (`README.md:71`). 58 of 59 skills carry it; `setup-pstack` does not. |
| Comment Sicko bundled into no-comments | `skills/no-comments/references/comment-sicko.md` | Used when "comment-sicko [is not] registered as a subagent" (`skills/no-comments/SKILL.md:19`) |
| Community fix #14 | `agents/comment-sicko.md`, no-comments | An unverifiable comment about an outside rule is kept under `REVIEW`, not deleted (`README.md:75`) |
| Community fix #24 | `scripts/watch-pr/*` | Fork PRs stay out of a watched stack; control characters stripped (`README.md:76`) |
| Not changed | `docs/guide/*`, `docs/harness/claude-code.md` | The guide still says setup "writes `~/.cursor/rules/pstack-models.mdc`" (`docs/guide/01-setup.md:25`) |

Sync policy: "Carry only bug fixes. A PR that changes what a skill tells the agent ... belongs upstream" (`MIRROR.md:36`). The last sync was 2026-11-29 (`SYNC-LOG.md:7`).

**Inference.** There are two Claude Code adapters. `docs/harness/claude-code.md` (upstream) is written for the plugin install (`/plugin install pstack@cursor-plugins`, `/pstack:` prefixes, registered `pstack:poteto-agent`). The mirror's install copies skill folders only (`README.md:34`: "a folder of plain Agent Skills (`skills/<name>/SKILL.md`)"). So `docs/`, `agents/poteto-agent.md` and `agents/comment-sicko.md` are not installed. The Harness section in poteto-mode and the bundled Comment Sicko prompt are what stand in for them.

## 2. What a repo must contain

### 2a. What the files say

| Artifact | Where | Required shape | Source |
|---|---|---|---|
| Verification skill | `<skills>/verify-<app>/SKILL.md`. `<skills>` is `.claude/skills/` in Claude Code and `.agents/skills/` in Codex | Frontmatter `name: verify-<app>` and a `description` ("without frontmatter the skill never registers"). Sections: **Launch, Doctor, Drive, Evidence, Cleanup, Helpers** | `skills/create-verification-skill/SKILL.md:9,25-32` |
| Feature map | `<skills>/verify-<app>/features/README.md` plus one file per feature, "aim for the top 3-5 to start" | Four H2s in order: `Sub-features`, `How to get to it (user POV)`, `Driving it with <harness>`, `Gotchas`. "Never weaken the journey to make it pass." | `skills/create-verification-skill/SKILL.md:36`; example at `skills/create-verification-skill/references/feature-map-example/` |
| Proof that the verify skill works | A run, not a file | "Run its own instructions end to end once: launch, doctor, drive ONE mapped feature ... clean up. After cleanup, confirm the evidence still exists" | `skills/create-verification-skill/SKILL.md:40` |
| Rule-to-enforcer table | "the agent instruction file" | "keep a table in the agent instruction file that pairs each rule with what enforces it ... If the rule was already there and nothing enforces it, that's a repeat" | `skills/correct/SKILL.md:30` |
| Checks that fail on past mistakes | Repo checks and CI | "Prove each new check fails on a real past mistake. Run the same command locally and in CI." | `skills/correct/SKILL.md:26` |
| Lint exceptions | On the offending line | "Exceptions go on the offending line with a reason, an expiry date, and a human's approval." | `skills/correct/SKILL.md:26` |
| Control CLI (recommended) | Called by the verify skill | "ask for a small control CLI that the skill calls instead". Traits: few composable commands, `--dry-run` on destructive ones, rich `--help`, errors that say what to do, JSON output | `docs/guide/06-verify-and-ship.md:75-82` |
| Repeatable dev setup | Repo | "seeded data, test users, and one command that brings the environment up the same way every time" | `docs/guide/06-verify-and-ship.md:84` |
| Decision log | `decisions.tsv` in the work dir, or `.audit/<task-slug>.tsv` | Columns `ts phase decision why evidence result`. "leave it out of git", commit only when a reviewer needs it | `skills/show-me-your-work/SKILL.md:15-22,46-48` |
| Plan file (multi-phase only) | Repo, temporary | "commit the plan to the repo for a while ... Delete it when the work lands." | `docs/guide/04-design.md:111` |
| Personal mode skill (optional) | `<skills>/<handle>-mode/SKILL.md`, landed by PR | Drafted from transcripts by `/automate-me` | `skills/automate-me/SKILL.md:77,91` |
| Skill edits from `/reflect` | A copy in `.claude/skills/<skill>/` | "copy the skill folder there and edit the copy. Never open a PR or push." | `skills/reflect/SKILL.md:17` |
| Formal verification skill (optional) | Project skill | Offered once by setup, for "concurrency, retries, a state machine, or a parser" | `docs/guide/01-setup.md:41`, `skills/setup-pstack/SKILL.md:84-86` |

`/maintain-verification-skill` keeps the map honest. It edits only the verify skill's own folder, never product code, and ends `clean`, `changed` (one PR) or `blocked` (`skills/maintain-verification-skill/SKILL.md:13-21`). The guide says run it "at least once a day, ideally from a scheduled automation" (`docs/guide/06-verify-and-ship.md:88`).

### 2b. Inference for this repo

| Item | Proposal |
|---|---|
| Verify skill name | `verify-content-analytics`, with features for: collect one Platform, rebuild the store from raw files, serve the decision page, the read interface the content creation repo uses |
| Drivers | No `control-ui`/`control-cli` (see section 3). Drive the page with Playwright or CDP and the binary through a PTY or plain exec, as `skills/poteto-mode/SKILL.md:112` allows |
| Control CLI | Subcommands of the Go binary, so the verify skill calls the product, not a helper script |
| Seed data | Synthetic raw files, because real sales data must not reach an outside model (see section 8) |
| One check command | One entry point (for example `make check`) that CI also runs |

## 3. Cursor-only features and what replaces them

| Feature | Used by | Claude Code | Codex | Source |
|---|---|---|---|---|
| `Task` subagent | Every playbook | `Agent`, `subagent_type: general-purpose` | `spawn_agent` | `skills/poteto-mode/SKILL.md:106` |
| `poteto-agent` registered subagent | Playbook delegates | Not installed by the skills CLI. Spawn a general subagent that first reads poteto-mode in full | Same | `skills/poteto-mode/SKILL.md:107` |
| `comment-sicko` registered subagent | `/no-comments` | General subagent with `references/comment-sicko.md` as its prompt | Same | `skills/no-comments/SKILL.md:19` |
| `environment: "cloud"` (cloud agents) | swarm, autopilot owners, shipping verifiers | Local agent in its own worktree (`isolation: "worktree"`) | Local worktree | `skills/swarm/SKILL.md:31`, `docs/harness/claude-code.md:24` |
| `/loop` | Autonomous run, Shipping, Autopilot `/loop 1h`, Bug fix | "built into Cursor and Claude Code" | No `/loop`: "wait between checks with a timed shell command" | `skills/poteto-mode/SKILL.md:112` |
| `AskQuestion` | setup-pstack, automate-me | `AskUserQuestion`; absent in `-p` mode, so ask in plain text | Ask in chat with numbered options | `skills/poteto-mode/SKILL.md:111`, `docs/harness/claude-code.md:10` |
| `create-skill` | Authoring a skill, automate-me | Anthropic `skill-creator` | Agent Skills format at agentskills.io | `skills/poteto-mode/SKILL.md:112` |
| `/deslop` (cursor-team-kit) | Before every commit | "reread the diff before commit and cut AI slop yourself" | Same | `skills/poteto-mode/SKILL.md:24,112` |
| `control-ui`, `control-cli` (cursor-team-kit) | Bug fix repro, Shipping verifiers, Autopilot live lane | Playwright/CDP for web, tmux/PTY for CLIs | Same | `skills/poteto-mode/SKILL.md:25,112` |
| Always-applied `.mdc` rules | Model settings | `~/.claude/rules/pstack-models.md`, auto-loaded | `~/.agents/pstack-models.md`, read at task start | `skills/setup-pstack/SKILL.md:10-12` |
| Transcripts | reflect, automate-me, eval, session pickup, show-me-your-work audit | `~/.claude/projects/<slug>/*.jsonl` | `~/.codex/sessions/YYYY/MM/DD/rollout-*.jsonl`, filtered on `payload.cwd` | `skills/poteto-mode/SKILL.md:109` |
| Bugbot | Babysit triage | Treat Bugbot threads as ordinary review threads; skip steps that start or configure it | Not covered | `docs/harness/claude-code.md:66` |
| Cursor Automations (routines, webhooks) | benny pack, `make-bot-ui` | "Skip with the line" | Not covered | `docs/harness/claude-code.md:65`; benny "is cursor-only" (`README.md:369`) |
| Cursor Projects | Many-agent coordination | No mapping | No mapping | `docs/guide/07-overnight.md:96` |
| Custom Mode (mode stays on every turn) | poteto-mode | No mapping. Re-type `/poteto-mode` per task | Same | `README.md:187`, `skills/poteto-help/SKILL.md:48` |
| "root agent's store (path in the system prompt)" | Autopilot-full decision trail | No mapping found | No mapping found | `skills/poteto-mode/playbooks/autopilot-full.md:12` |

Skip protocol (plugin adapter only): "put one line in your reply, `Skipped in Claude Code: <step>. <reason>.`, then go on to the next step. Do not stop, ask, or retry." (`docs/harness/claude-code.md:61`). The mirror's Harness section has no equivalent line.

Inconsistency in the files: `skills/poteto-help/SKILL.md:48` says "Custom Modes and `/loop` are Cursor features", while `skills/poteto-mode/SKILL.md:112` says `/loop` is built into Claude Code too.

Invocation: 58 skills are `disable-model-invocation: true`. In Claude Code "The `Skill` tool refuses most pstack skills", so a skill that runs another one reads `<pstack>/skills/<name>/SKILL.md` (`docs/harness/claude-code.md:12`). poteto-mode says "Bundled skills live at `../<name>/SKILL.md` from this file" (`skills/poteto-mode/SKILL.md:11`). In Codex, `$skill` still runs a marked skill (`README.md:71`).

## 4. What the playbooks require of checks and the PR flow

| Playbook | Requires of the repo | Key wording |
|---|---|---|
| Feature (`playbooks/feature.md`) | `architect` first; a named data shape; delegate code to a subagent or `arena` ("Mandatory: no skip-with-reason escape"); verify on the matching surface; small ordered commits; `interrogate` if contested; Opening a PR | "'Inconclusive' or wrong-surface is not a pass." (`:13`) |
| Bug fix (`playbooks/bug-fix.md`) | Reproduce yourself through the control skill; binary-search the cause with runtime evidence; failing repro lands before the fix in git history; `tdd` when a cheap test path exists | "Every shipped line traces to runtime evidence." (`:5`); "Unit tests show branch behavior, not bug absence." (`:10`) |
| Prototype (`playbooks/prototype.md`) | An isolated scratch dir apart from production source; variants behind one switcher; screenshots or observed output; no tests | "No decision means no prototype. Route to Feature." (`:7`) |
| Autonomous run (`playbooks/autonomous-run.md`) | A checkable exit predicate; a wake mechanism (`/loop`, watcher subagent, heartbeat); a show-me-your-work row per iteration | "never relax the predicate to declare victory" (`:11`) |
| Autopilot-full (`playbooks/autopilot-full.md`) | `gh` (or Origin) as forge; one owner per PR, in parallel off trunk, never stacked; repo checks runnable per touched path; swarm verification with a live lane; owners rebase and `--force-with-lease` their own branch; owner merges after the verdict | "Green CI alone never authorizes a merge." (`:17`); "Never give or bypass an approval the forge enforces" (`:20`) |
| Autopilot-stack (`playbooks/autopilot-stack.md`) | As Autopilot-full, but stop at verified and hand over; stack only on a PR it builds on | "After the handoff, nobody pushes without the operator's go." (`:5`) |
| Shipping (`playbooks/shipping.md`) | One verifier per PR that did not write it, posting `PASS`, `PASS+NOTES` or `FAIL` on the PR; land bottom-up with `gh pr merge <pr> --squash`; `git patch-id` to keep a verdict across rebases; `scripts/watch-pr/watch-pr --queued-stack` under `/loop` | "Green CI and an approving bot review are not verdicts" (`:5`) |
| Babysit (`playbooks/babysit.md`) | Watcher `scripts/watch-pr/watch-pr` (GitHub only); order conflicts, threads, CI; one rebuild for a flake | "Never rebase, retarget, or force-push." (`:7`); "Babysitting never authorizes merging." (`:10`) |
| Opening a PR (`playbooks/opening-a-pr.md`) | Work from a worktree off trunk; title `type(scope): subject`; body under 40 lines with `## Why`, `## What changed`, `## Scope`, `## Tradeoffs`, `## Blast Radius`, `## Verification`; open ready, `gh pr create` without `--draft` | "Opening a PR does not start a babysit." (`:9`) |
| Worker rules (`skills/poteto-mode/worker.md`) | Every spawned agent reads it first | "Never call a tool that shows a person a question." (`:7`); "Open every PR ready for review, never as a draft." (`:8`) |

Tooling the PR playbooks need (says): `watch-pr` is a Bun script (`#!/usr/bin/env bun`, `scripts/watch-pr/watch-pr:1`) that runs `bun install --frozen-lockfile` on first use (`scripts/bootstrap.ts:35-37`). Bun is at `/opt/homebrew/bin/bun` on this Mac.

**Inference for this repo.**

- "He approves every merge at first" fits Babysit, Autopilot-stack and Shipping-on-request. Autopilot-full merges on its own verdict, so it does not fit until merges are automated.
- The structural way to hold that rule is a forge-enforced approval (branch protection or a ruleset on `main`), which Autopilot-full is told never to bypass. GitHub offers protected branches on private repos only on paid plans. I did not check this org's plan.
- CI needs one workflow that runs the same check command as local, on every PR.

## 5. Overnight and unattended runs

### What the files say

| Item | Source |
|---|---|
| Earn trust first: done once by hand, tools available, every stage can stop the line, repeated failures turned into checks. "Make the loop autonomous only after all four hold." | `docs/guide/07-overnight.md:11-16` |
| Contract: goal, "done means ...", fresh worktree off `<base>`, "don't ask me before committing", `/loop until done`, an escape hatch | `docs/guide/07-overnight.md:22-36` |
| Session overrides "Don't stop" / "going to bed" / "run until done" keep it going | `skills/poteto-mode/SKILL.md:80` |
| Unattended work routes to `figure-it-out` with a show-me-your-work log | `docs/guide/07-overnight.md:38` |
| Morning audit: `/show-me-your-work`; it ends with an "Attention" section from a reviewer "on another vendor's model" | `skills/show-me-your-work/SKILL.md:67-74` |
| Pause: `wip:` commit plus resume note; resume through Session pickup | `skills/poteto-mode/playbooks/pause-safely.md:7-8` |
| Self-starting loops are Cursor Automations (benny), "cursor-only" | `docs/guide/07-overnight.md:111-118`, `README.md:369` |
| "A duration is not a finish condition." | `docs/guide/07-overnight.md:120` |

### Inference: what it looks like without Cursor

| Start method | Claude Code | Codex | Limits |
|---|---|---|---|
| Interactive, then leave | `/poteto-mode im going to bed ... /loop until done` | `$poteto-mode ...` plus a timed `sleep` loop in the shell | The Mac must stay awake with the session open |
| Scheduled headless on the Mac | `claude -p "/poteto-mode ..."` from launchd. The adapter expects `-p` ("In `-p` mode it is absent", `docs/harness/claude-code.md:10`) | `codex exec` from launchd | Whether slash or `$` invocation works headless is unverified |
| Cloud scheduled agent | Possible, but the store, raw files and OAuth tokens live on the Mac | Same | Conflicts with keeping credentials local |

Bad fit: GitHub Actions running an agent over this repo, because the agent would read sales data in a hosted runner.

## 6. Model roles, defaults and what setup-pstack writes

### Defaults (says)

| Role (settings line) | Default slug | Claude Code mapping | Source |
|---|---|---|---|
| `feature, refactoring`, `bug-fix`, `perf-issue`, `hillclimb`, `judgment and prose` | `claude-opus-5-5-xhigh-fast` | `opus xhigh` | `skills/setup-pstack/SKILL.md:65-69`, `docs/harness/claude-code.md:46` |
| `swarm workers` (also all verification, trivial edits) | `claude-opus-5-5-high-fast` | `opus high` | `skills/setup-pstack/SKILL.md:72`, `skills/poteto-mode/SKILL.md:96` |
| `arena runners`, `interrogate reviewers` | `claude-fable-5-2-high, claude-opus-5-5-high-fast, gemini-4-neon-xhigh` | `fable high`, `opus high`, `inherit-parent` | `skills/setup-pstack/SKILL.md:70,73` |
| `arena cross-judge pool` | `claude-opus-5-5-high-fast, gemini-4-neon-xhigh` | Judge must come from another vendor than the parent; Fable counts as Claude | `skills/arena/SKILL.md:28` |

Rules: "No role runs above xhigh." "Fable 5.2 ... runs outside a panel only when the user named it for this task or two Opus 5.5 xhigh runs of the same brief failed its check." (`skills/poteto-mode/SKILL.md:94-96`). Budgets `large`/`medium`/`small` lower each role 0, 1 or 2 steps (`skills/setup-pstack/SKILL.md:40-44`).

### What setup-pstack writes and where (says)

| Harness | File | Format |
|---|---|---|
| Claude Code | `~/.claude/rules/pstack-models.md` | No frontmatter; `# defaults: 3`, `# budget: ...`, one `role: model effort` line per role; whole file overwritten. "Never put the role lines in `CLAUDE.md` or `AGENTS.md`." (`docs/harness/claude-code.md:47`) |
| Codex and others | `~/.agents/pstack-models.md` | Same lines; not auto-loaded, read at task start (`skills/setup-pstack/SKILL.md:12`) |

Both files are user-level, outside the repo. Neither exists on this Mac today (`~/.claude/rules/` is absent). setup-pstack then offers `/create-verification-skill` and `/create-formal-verification-skill` once each (`skills/setup-pstack/SKILL.md:80-86`).

### Inference

- The panel defaults put Fable in `arena runners` and `interrogate reviewers`. `inherit-parent` runs on the parent model, which may be Fable. Darrell's global agent instructions cap subagents at `opus` and forbid inheriting Fable. Setup would need non-default panel lines, for example `opus high, sonnet high`, and no `inherit-parent` in Claude Code.
- In Claude Code alone every runner is Claude, so the arena judge is skipped ("When no model from another vendor can run, the coordinator skips the judge", `docs/guide/04-design.md:25`) and show-me-your-work's cross-vendor review cannot run. Codex is the only other vendor in this setup. pstack has no mechanism for one harness to call the other.
- Codex model names for the settings file were not determined.

## 7. TypeScript assumptions and Go equivalents

pstack's only language skill is `typescript-best-practices` (`paths: ["**/*.ts", "**/*.tsx"]`, `skills/typescript-best-practices/SKILL.md:4`). The principle it grounds is language-neutral: "Make illegal states unrepresentable, brand primitives, parse external data at boundaries" (`skills/principle-type-system-discipline/SKILL.md:3`). Its rows are in the left column. The Go column is my inference. Linter names were checked against `golangci-lint linters` on this Mac.

| TypeScript rule (says) | Go equivalent (inference) | Enforced by |
|---|---|---|
| Discriminated unions | Sealed interface (unexported method) plus type switch | `gochecksumtype` |
| Exhaustiveness (`never` in default arm) | Exhaustive `switch` over enum constants | `exhaustive` |
| Branded types | Defined types (`type PostID string`) made only by a `Parse...` function | Compiler |
| `unknown` over `any` | `any` and `map[string]any` stop at the decode boundary; decode into typed structs | `forbidigo` on `any` outside boundary packages |
| No `as` casts | No forced type assertion `x.(T)` without `, ok` | `forcetypeassert` |
| Narrowing hierarchy | type switch > `errors.As`/`errors.Is` > comma-ok assertion | `errorlint` |
| `satisfies` over `as` | `var _ Iface = (*T)(nil)` | Compiler |
| Schemas before guards, schema-derived types | Generate from the owning schema (SQL schema to Go with a generator such as sqlc; API types from the platform's published schema) | Generated code plus a CI diff check |
| Object args | Options struct for wide signatures | Review |
| Real tests, no mocks of what can run | Real SQLite in `t.TempDir()`; `httptest.Server` with recorded responses for platform APIs; `go test -race` | `go test` |
| Structured telemetry, no `console.log` | `log/slog`; ban `fmt.Print*` and `log.Print*` in shipped code | `forbidigo` |
| Hide internals so the wrong import fails (`skills/correct/SKILL.md:19`) | `internal/` packages (compiler-enforced) and import rules | Compiler, `depguard` |

Repo-specific rule this table should carry: "A missing number is never stored as zero" maps to a nullable type in the store layer. That is a type-level rung, not a written rule.

Other TypeScript and tooling assumptions:

- `watch-pr` (Babysit, Shipping) and `statechart` are TypeScript run by Bun. They are tools, not product code, so they need Bun on the machine, not a Go port.
- Comment Sicko keeps "Doc comments that define a public API contract" and suppressions only when the rule is faulty, pedantic or style-only (`agents/comment-sicko.md`). Its prompt names eslint and TypeScript suppressions. **Inference:** Go has comment-shaped directives (`//go:build`, `//go:embed`, `//go:generate`) and `//nolint`. A Go rules file should tell it that directives are code.

## 8. Conflicts with a routing-only `AGENTS.md` and per-folder contracts

Standing decision (issue #1): ICM wins on file layout, pstack wins on how rules are enforced.

| # | pstack says | ICM says | Conflict | Resolution (inference) |
|---|---|---|---|---|
| 1 | Keep the rule table "in the agent instruction file" (`skills/correct/SKILL.md:30`) | `AGENTS.md` "routes and never holds content", under about 60 lines (`icm-architect/SKILL.md:18`); `_meta/` holds "schema and rules" (`references/core.md:55`) | Direct | Table in its own file (for example `_meta/rules.md`); `AGENTS.md` gets one routing row naming it, so `/correct` finds it. Encode the routing-only rule as a check (line count, no content tables) so pstack's own method holds it |
| 2 | Always-applied rules map to "`CLAUDE.md`, or `AGENTS.md` when no `CLAUDE.md` exists" (`docs/harness/claude-code.md:55`) | `CLAUDE.md` holds `@AGENTS.md` and nothing else (`references/core.md:54`) | Partial: an agent told to "add an always-applied rule" writes into `CLAUDE.md` | Rules go to the rules file; `CLAUDE.md` stays a pointer. The model settings file is already exempt (`docs/harness/claude-code.md:47`) |
| 3 | Verify skill in `.claude/skills/verify-<app>/` and `.agents/skills/verify-<app>/` (`skills/create-verification-skill/SKILL.md:9`) | One home per fact; a link beats a copy (`references/core.md:64`) | Two harness folders | One real folder, one symlink. Harness discovery paths are fixed, so this is pstack's call |
| 4 | A skill folder's contract is its `SKILL.md` | "Every working folder has a contract", a `CONTEXT.md` (`icm-architect/SKILL.md:20`) | Duplicate contract | Skill folders are exempt; write why in the nearest `CONTEXT.md`, as invariants allow (`icm-architect/SKILL.md:15`) |
| 5 | Scripts and control CLI are product-adjacent code | Scripts live in `_tools/` (`icm-architect/SKILL.md:26`) | Go-specific: `./...` patterns skip "Files and directories with names beginning with `_` or `.`" (`go help packages`) | No Go code under `_`-prefixed folders, or it escapes `go build`, `go vet`, `go test` and lint. Keep the control CLI in the Go module |
| 6 | Numbered stage folders are ICM's sequence (`icm-architect/SKILL.md:19`) | Go package names cannot start with a digit | Go-specific | Keep numbering out of the Go source tree |
| 7 | Decision logs stay out of git by default (`skills/show-me-your-work/SKILL.md:46`) | "Status lives on disk" (`icm-architect/SKILL.md:25`) | Mild | Gitignore `decisions.tsv` and `.audit/`; commit a trail only when a PR needs it |
| 8 | Each step reads poteto-mode, its playbook, worker.md and every principle leaf it applies | A step loads under about 8,000 tokens (`references/core.md:72`) | Mild: pstack loads by skill, not by `CONTEXT.md` inputs | `CONTEXT.md` files carry folder rules; pstack skills carry method. Neither duplicates the other |
| 9 | `/reflect` copies a skill into `.claude/skills/<skill>/` and edits the copy (`skills/reflect/SKILL.md:17`) | One home per fact | A local fork of an installed pstack skill | Allow only for project-owned skills; route pstack fixes upstream, as `MIRROR.md:36` does |

Conflicts with Darrell's own global agent instructions (not ICM, but they change "follow pstack closely"):

| pstack | Global instruction | Note |
|---|---|---|
| PR body: six headings, under 40 lines (`worker.md:10`, `opening-a-pr.md:7`) | PR descriptions are 1-3 bullets | Pick one per repo |
| Fable in panels; `inherit-parent` | Subagents `opus` or lower; never inherit Fable | Override in setup-pstack |
| Cross-vendor review (arena judge, interrogate Gemini seat, show-me-your-work reviewer) | Map: sales data and credentials are "not sent to an outside model" | Decide whether OpenAI or Google count as outside; keep real data out of what reviewers read |

## 9. Install command and skill dependencies

### Install (says)

- Mirror: `npx skills add backnotprop/pstack`, then pick skills and agents (`README.md:36-40`).
- Plugin, Claude Code only, upstream without the mirror's fixes: `/plugin marketplace add cursor/plugins`, then `/plugin install pstack@cursor-plugins` (`README.md:105-108`).
- skills CLI flags: `-a/--agent` (`claude-code`, `codex`), `-s/--skill` (`'*'` for all), `-g` user scope, `-y` no prompts (`vercel-labs/skills docs/commands.md`). Project dirs: Claude Code `.claude/skills/`, Codex `.agents/skills/` (`docs/agents.md`). Requires Node 22.20 or later.

### Dependencies (says, `README.md:46-65`)

| Skill | Also install |
|---|---|
| `teach` | `how`, `why` |
| `technical-writing` | `unslop` |
| `architect` | `arena` |
| `blast-radius` | `arena`, `how`, `why`, `unslop` |
| `create-verification-skill` | `maintain-verification-skill` |
| `create-formal-verification-skill` | `maintain-formal-verification-skill`, `statechart` |
| `ketchup` | `bro` |
| `ketchup-video` | `ketchup`, `bro` |
| `poteto-mode` | all `principle-*` skills and most of the other skills |
| `poteto-help` | the skills you want help with |

Standalone: `unslop`, `bro`, `how`, `why`, `tdd`, `typescript-best-practices`, `arena`, `swarm`, `interrogate`, `reflect`, `show-me-your-work`, `figure-it-out`, `automate-me`, `correct`, `benchmark-checklist`, `in-your-own-words`, `sharpen`, `reframe`, `statechart`.

Not listed in that table, but in the files: `interrogate` runs arena phases (`skills/interrogate/SKILL.md:17`) and the `in-your-own-words` skill (`:13`). The bundled Comment Sicko prompt runs `/why`. Skills that spawn subagents read poteto-mode's Subagents section for effort (`README.md:65`).

### Name collisions on this Mac (checked)

`tdd` and `teach` already exist in `~/.claude/skills/` and `~/.agents/skills/`, as symlinks to `~/.agents/sources/mattpocock-skills/`. A user-scope (`-g`) pstack install would collide with them. A project install does not touch them.

## What this means for the decision

**What a repo must contain.** In order:

1. `AGENTS.md` (routing only) and `CLAUDE.md` containing `@AGENTS.md`.
2. A rules file holding the rule-to-enforcer table, one row in `AGENTS.md` pointing to it. Columns: rule, mistake evidence, rung (architecture, types/lint, test, JEV question, written), enforcer, proof it fails. The JEV rung is this repo's addition; pstack's ladder stops at docs.
3. `.agents/skills/verify-content-analytics/` with `SKILL.md` (Launch, Doctor, Drive, Evidence, Cleanup, Helpers) and `features/README.md` plus 3-5 feature files. `.claude/skills/verify-content-analytics` is a symlink to it. It must pass one run end to end before use.
4. A project-local Go practices skill (`paths: ["**/*.go"]`) with the section 7 table, in place of `typescript-best-practices`.
5. One check command and `.golangci.yml` with the section 7 linters. A CI workflow runs the same command on every PR.
6. Control subcommands in the Go binary, synthetic seed data, and one command that brings the environment up.
7. `.gitignore` entries: `decisions.tsv`, `.audit/`, credentials.
8. The pstack skills and `skills-lock.json`, installed at project scope.
9. A forge-enforced approval on `main`, so the "Darrell approves every merge" rule is structural.

**Cursor-only dependencies.** Automations, Bugbot, cloud agents, Projects, Custom Modes, `cursor-team-kit` (`deslop`, `control-ui`, `control-cli`) and `create-skill`. The mirror's Harness section substitutes all but Automations, Projects and Custom Modes. `make-bot-ui` and benny are unusable. Autopilot-full's "root agent's store" has no mapping.

**Checks and PR flow.**

- Every playbook ends in Opening a PR: a worktree off `main`, `type(scope): subject`, a ready PR through `gh`.
- Verification must be on the real surface. A green build or green CI is never a verdict.
- Shipping and Autopilot need a verifier that is not the author, `git patch-id`, and Bun for `watch-pr`.
- While Darrell approves every merge, use Babysit, Autopilot-stack and Shipping on request, not Autopilot-full.

**Overnight runs.** Only after the four trust conditions hold. Start them with Claude Code `/loop` in an open session, or with headless `claude -p` or `codex exec` from launchd on the Mac. Never use a hosted runner, because the data and tokens are local.

**Models and setup-pstack.** It writes `~/.claude/rules/pstack-models.md` and `~/.agents/pstack-models.md`, outside the repo. Defaults are Opus 5.5 xhigh for code and judgment, high for swarm and verification, and Fable/Opus/Gemini panels. Darrell's setup needs panels without Fable or `inherit-parent`. Cross-vendor judging only exists if Codex is used for it.

**Go.** Replace `typescript-best-practices` with a Go skill and linters (section 7). Keep Go code out of `_`-prefixed and numbered folders.

**Install command** (run from the repo root; project scope, both harnesses, all skills because poteto-mode routes to "most of the other skills"):

```bash
npx skills add backnotprop/pstack --skill '*' -a claude-code codex -y
```

To trim, keep at least `poteto-mode`, all 24 `principle-*`, `architect`, `arena`, `swarm`, `interrogate`, `in-your-own-words`, `unslop`, `technical-writing`, `no-comments`, `why`, `how`, `tdd`, `benchmark-checklist`, `show-me-your-work`, `figure-it-out`, `ketchup`, `bro`, `correct`, `reflect`, `setup-pstack`, `create-verification-skill`, `maintain-verification-skill`, and `poteto-help`. Drop `make-bot-ui` (Cursor-only) and `typescript-best-practices`.

**File-layout conflicts.** Nine are listed in section 8. The direct one is `/correct`'s rule table, resolved by a rules file that `AGENTS.md` routes to and a check that keeps `AGENTS.md` routing-only.

## Could not determine

- How the skills CLI lays out a two-agent project install (copy or symlink, which folder holds the real files) and whether it copies `scripts/` and `references/`. Not run, by instruction.
- Whether `/poteto-mode` works as a prompt to `claude -p`, and whether `$poteto-mode` works in `codex exec`.
- Which skill wins in Claude Code when project and user skills share a name (`tdd`, `teach`).
- Codex `spawn_agent` model and effort parameters, and the model names for `~/.agents/pstack-models.md`.
- Whether the `darrelldoesdevops` org plan allows branch protection on private repos.
- Upstream `cursor/plugins` was not read directly. Upstream claims rest on the mirror's `upstream` branch (`d2e37b1`).
- `create-formal-verification-skill`, `statechart`, `recall`, `blast-radius` and the benny pack were not read in full. The ticket does not name them.

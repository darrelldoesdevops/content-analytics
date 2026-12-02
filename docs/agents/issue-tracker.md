# Issue tracker: GitHub

Issues and specs for this repo live in `darrelldoesdevops/content-analytics`. Use `gh` after checking `gh auth status` and the repo remote.

## Wayfinding operations

- The canonical map is a GitHub issue labelled `wayfinder:map`. Its body has only `## Destination`, `## Notes`, `## Decisions so far`, `## Not yet specified`, and `## Out of scope`. Keep open tickets out of the body; find them through the map's native subissues.
- Each Wayfinder ticket is a native child issue with one `## Question` and exactly one type label: `wayfinder:research`, `wayfinder:prototype`, `wayfinder:grilling`, or `wayfinder:task`.
- Create tickets first, then add native issue dependencies in a second pass. An open, unassigned child with no open blockers is on the frontier. Assign a ticket to the person driving it before working on it.
- Research tickets gather external or local source facts. Prototype and grilling tickets require Darrell's live reaction or decision. Task tickets are manual work that unblocks a decision.
- Put the answer in a resolution comment, close the ticket, and add a linked one-line gist to `## Decisions so far`. A map creation session does not resolve a ticket. Keep `## Not yet specified` for in-scope questions that cannot yet be stated precisely; remove a fog item when it becomes a ticket.
- Name maps and tickets by their linked titles in human-facing text. Use native subissues and dependencies rather than bare issue numbers in the map body.
- This repo uses the personal GitHub account `DarrellTang`. Research findings go on a pushed `research/<name>` branch that is never merged; the ticket's resolution comment links the file.

## Build work

- Build issues carry `ready-for-agent` and are not Wayfinder tickets.
- Each stage from issue to merge, and the skill that runs it: [factory.md](factory.md).
- Inside a session Darrell has open, the agent starts every unblocked `ready-for-agent` issue without asking: at most 4 at a time, each in its own worktree. It starts newly unblocked issues as Darrell merges.
- Nothing picks up work on a schedule: no launchd job, `/loop` or headless `claude -p` or `codex exec` starts build work until Darrell decides to allow it.
- Darrell approves every merge. Issues that need his judgment (the page's look, Label approval, JEV wording) come to him as questions, not as approvals to start.

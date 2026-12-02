# Rules and their enforcers

Each rule pairs with what fails when it is broken. `/correct` adds a row when Darrell corrects a repeated mistake; drop a row once its mistake can't happen. Changing this table needs Darrell.

| Rule | Enforcer | Fails with |
|---|---|---|
| No tracked file matches `.gitignore`: credentials (`.env`, `client_secret*.json`, `.yt-token*.json`), the Chrome profile (`.chrome-profile/`), or `data/` | `just check` (`git ls-files --cached --ignored`) | The tracked paths and `git rm --cached` |
| `AGENTS.md` stays routing only, at most 60 lines | `just check` | The line count |
| Go files are gofmt-formatted | `just check` (`gofmt -l`) | The unformatted files |
| Go code passes `go vet` | `just check` | vet's findings |
| Go code passes golangci-lint's standard linters | `just check` (`golangci-lint run`) | The linter's findings |
| Go code passes revive, set to Go Code Review Comments except that exported names need no doc, and staticcheck's ST style checks | `just check` (`golangci-lint run` with `.golangci.yml`) | The linter's findings |
| A Go comment is only a package doc, a doc on an exported top-level declaration or on an exported field or method of an exported type (not in `_test.go` files), a `//go:`, `//nolint` or `// Code generated` directive, or a license header. Generated files are skipped | `just check` (`go test ./...`: `TestStrayComments` in `internal/lint/`) | Each stray comment's file:line and first line |
| A store migration is one SQL file in `internal/store/migrations/`, named `YYYYMMDDTHHMM-what.sql` by the UTC time it was written; none gets a number or joins a shared list (the five numbered before this rule are frozen) | `just check` (`go test ./...`: `TestOneFilePerMigration` in `internal/store/`) | Each misnamed file, any entry added to the `numbered` list, or two migrations sharing a minute |
| Tests pass | `just check` (`go test ./...`) | The failing test |
| The same check runs locally and on GitHub | `.github/workflows/check.yml` runs `just check` on every pull request and push to `main` | A failed `check` run on the pull request |
| A pull request that touches what only Darrell approves is flagged for him | `.github/workflows/protected.yml` diffs the pull request against its base and matches `.github/protected-paths.txt` | Nothing fails: the `needs-darrell` GitHub label and one comment listing the paths |
| A pull request body follows `.github/pull_request_template.md`: `## Why`, `## What changed` and `## Verification` present, headings in the order Why, What changed, Scope, Tradeoffs, Blast Radius, Verification, a fenced block of commands and output under Verification, and at most 40 lines outside `<details>` | `.github/workflows/pr-body.yml` runs `.github/scripts/pr_body.py` on the event payload's body when a pull request is opened, edited, synchronized or reopened; `just check` runs it on `testdata/prbody/` | A failed `pr-body` run listing each missing or out-of-order heading, the missing fenced block, or the line count |
| Verification shows more than `just check`: its fenced blocks hold at least one line that is not a `just check` command or its output | `.github/scripts/pr_body.py` in the `pr-body` run; `just check` fails unless it rejects `testdata/prbody/fenced-just-check.json` | A failed `pr-body` run: Verification's fenced blocks show only `just check` |
| Each tracked `testdata/` file is at most 400 lines and 16 KB, keeping only the fields a test uses, unless listed with a reason in `internal/lint/big-fixtures.txt` (a protected path) | `just check` (`go test ./...`: `TestFixtureSize` in `internal/lint/`) | Each oversized file's lines and bytes, a listed file without a reason, or a listed file that now fits or is gone |
| `store.sqlite` stays out of the data repo | `content-analytics-data/.gitignore` | `git add` skips it |

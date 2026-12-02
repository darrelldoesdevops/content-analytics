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
| Tests pass | `just check` (`go test ./...`) | The failing test |
| The same check runs locally and on GitHub | `.github/workflows/check.yml` runs `just check` on every pull request and push to `main` | A failed `check` run on the pull request |
| A pull request that touches what only Darrell approves is flagged for him | `.github/workflows/protected.yml` diffs the pull request against its base and matches `.github/protected-paths.txt` | Nothing fails: the `needs-darrell` GitHub label and one comment listing the paths |
| A pull request body follows `.github/pull_request_template.md`: `## Why`, `## What changed` and `## Verification` present, headings in the order Why, What changed, Scope, Tradeoffs, Blast Radius, Verification, a fenced block of commands and output under Verification, and at most 40 lines outside `<details>` | `.github/workflows/pr-body.yml` runs `.github/scripts/pr_body.py` on the event payload's body when a pull request is opened, edited, synchronized or reopened; `just check` runs it on `testdata/prbody/` | A failed `pr-body` run listing each missing or out-of-order heading, the missing fenced block, or the line count |
| `store.sqlite` stays out of the data repo | `content-analytics-data/.gitignore` | `git add` skips it |
| Each package imports only the internal packages its layer allows: domain, store, pass, collectors (never each other), page, `cmd/ca`, fakes, `internal/verify`, `internal/jev`, `tools/**`. Nothing imports `cmd/**`; platform fakes import nothing internal | `just check` (`go test ./...`: `TestLayers` in `internal/lint/layers_test.go` runs `go list` on the default and `-tags verify` builds against the table there) | Each forbidden edge, and each package in no layer |
| The default `ca` build has no fake collector, no `--fake` flag and ignores `CA_NOW` | `just check` (`go test ./...`: `TestBuilds` in `cmd/ca/build_test.go`) | The fake symbol found in the binary, or `--fake` accepted |
| A credential file is read only through `secretfile.Open`, which refuses one git does not ignore or does track; no other package runs `git check-ignore` except `internal/datarepo` | `just check` (`go test ./...`: `TestCheckIgnore` in `internal/lint/layers_test.go`) | Each file that runs `check-ignore` |
| No browser automation library in the module (`chromedp`, `go-rod`, `playwright-community`, `tebeka/selenium`); browser-only numbers come through Claude in Chrome (#71) | `just check` (`golangci-lint run`: `depguard` in `.golangci.yml`) | The import and decision #71 |
| `exec.Command`, `exec.CommandContext` and `exec.LookPath` only in `internal/datarepo`, `internal/secretfile`, `internal/checkout/session.go` (the Vercel CLI's own login, #66) and `_test.go` files | `just check` (`golangci-lint run`: `forbidigo` in `.golangci.yml`) | Each call and #66 |
| Tests never reach a real login or browser: `go test` runs with `HOME` a temp dir, `VERCEL_CLI=/usr/bin/false` and no `vercel`, `gh` or `chrome` on `PATH` | `just check` | The test that needed one |

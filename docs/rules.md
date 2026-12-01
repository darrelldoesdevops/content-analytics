# Rules and their enforcers

Each rule pairs with what fails when it is broken. `/correct` adds a row when Darrell corrects a repeated mistake; drop a row once its mistake can't happen. Changing this table needs Darrell.

| Rule | Enforcer | Fails with |
|---|---|---|
| No tracked file matches `.gitignore`: credentials (`.env`, `client_secret*.json`, `.yt-token*.json`), the Chrome profile (`.chrome-profile/`), or `data/` | `just check` (`git ls-files --cached --ignored`) | The tracked paths and `git rm --cached` |
| `AGENTS.md` stays routing only, at most 60 lines | `just check` | The line count |
| Go files are gofmt-formatted | `just check` (`gofmt -l`) | The unformatted files |
| Go code passes `go vet` | `just check` | vet's findings |
| Go code passes golangci-lint's standard linters | `just check` (`golangci-lint run`) | The linter's findings |
| Tests pass | `just check` (`go test ./...`) | The failing test |
| The same check runs locally and on GitHub | `.github/workflows/check.yml` runs `just check` on every pull request and push to `main` | A failed `check` run on the pull request |
| A pull request that touches what only Darrell approves is flagged for him | `.github/workflows/protected.yml` diffs the pull request against its base and matches `.github/protected-paths.txt` | Nothing fails: the `needs-darrell` GitHub label and one comment listing the paths |
| `store.sqlite` stays out of the data repo | `content-analytics-data/.gitignore` | `git add` skips it |

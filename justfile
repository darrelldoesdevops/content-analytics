data_repo := "https://github.com/darrelldoesdevops/content-analytics-data.git"

default:
    @just --list

# Clone the private data repo into data/ when it is missing
setup:
    #!/usr/bin/env bash
    set -euo pipefail
    if [ -d data/.git ]; then
        echo "data/ already cloned"
    elif [ -e data ]; then
        echo "data/ exists but is not a git clone; move it aside and run just setup again" >&2
        exit 1
    else
        git clone {{ data_repo }} data
    fi

# The one check command, the same locally and in CI
check:
    #!/usr/bin/env bash
    set -euo pipefail
    ignored=$(git ls-files --cached --ignored --exclude-per-directory=.gitignore)
    if [ -n "$ignored" ]; then
        echo "Tracked files match .gitignore (credentials, Chrome profile or data/). Untrack them with git rm --cached:" >&2
        echo "$ignored" >&2
        exit 1
    fi
    agents_lines=$(awk 'END { print NR }' AGENTS.md)
    if [ "$agents_lines" -gt 60 ]; then
        echo "AGENTS.md has $agents_lines lines; keep it routing only, at most 60" >&2
        exit 1
    fi
    python3 .github/scripts/pr_body.py testdata/prbody/follows-template.json >/dev/null && ! python3 .github/scripts/pr_body.py testdata/prbody/just-check-passed.json >/dev/null && ! python3 .github/scripts/pr_body.py testdata/prbody/fenced-just-check.json >/dev/null && python3 .github/scripts/pr_body.py testdata/prbody/plain-language.json >/dev/null && ! python3 .github/scripts/pr_body.py testdata/prbody/long-sentence.json >/dev/null || { echo "pr_body.py must pass testdata/prbody/follows-template.json and plain-language.json, and fail just-check-passed.json, fenced-just-check.json and long-sentence.json" >&2; exit 1; }
    for f in why-hint-only why-placeholder why-unclosed-comment; do
        if out=$(python3 .github/scripts/pr_body.py "testdata/prbody/$f.json") || [[ "$out" != *"## Why needs at least"* ]]; then
            echo "pr_body.py must fail testdata/prbody/$f.json because ## Why holds no real text; it printed: $out" >&2
            exit 1
        fi
    done
    for want in testdata/protected/*.labels; do
        if ! got=$(python3 .github/scripts/protected.py "${want%.labels}.ndjson" .github/protected-paths.txt) || [ "$got" != "$(cat "$want")" ]; then
            echo "protected.py labels ${want%.labels}.ndjson [${got//$'\n'/ }]; $want expects [$(tr '\n' ' ' < "$want")]" >&2
            exit 1
        fi
    done
    if [ -z "$(git ls-files --cached --others --exclude-standard -- '*.go')" ]; then
        echo "just check passed: no Go files yet, so gofmt, go vet, golangci-lint and go test were skipped"
        exit 0
    fi
    unformatted=$(git ls-files -z --cached --others --exclude-standard -- '*.go' | xargs -0 gofmt -l)
    if [ -n "$unformatted" ]; then
        echo "Not gofmt-formatted. Run gofmt -w on:" >&2
        echo "$unformatted" >&2
        exit 1
    fi
    go vet ./...
    golangci-lint run
    export GOCACHE="$(go env GOCACHE)" GOMODCACHE="$(go env GOMODCACHE)" GOPATH="$(go env GOPATH)"
    test_home=$(mktemp -d)
    trap 'rm -rf "$test_home"' EXIT
    test_path=""
    IFS=: read -ra path_dirs <<< "$PATH"
    for d in "${path_dirs[@]}"; do
        if [ -e "$d/vercel" ] || [ -e "$d/gh" ] || [ -e "$d/chrome" ]; then
            shim=$(mktemp -d "$test_home/path.XXXXXX")
            for f in "$d"/*; do
                case "${f##*/}" in vercel|gh|chrome) ;; *) ln -s "$f" "$shim/" ;; esac
            done
            d=$shim
        fi
        test_path="${test_path:+$test_path:}$d"
    done
    HOME="$test_home" VERCEL_CLI=/usr/bin/false PATH="$test_path" go test ./...
    echo "just check passed"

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

# The one check command, the same locally and in CI. It runs in its own TMPDIR and deletes it when it ends
check:
    #!/usr/bin/env bash
    set -euo pipefail
    outer_tmp=$(cd "${TMPDIR:-/tmp}" && pwd -P)
    check_tmp=$(mktemp -d "$outer_tmp/just-check.XXXXXX")
    touch "$check_tmp/.made-by-just-check"
    trap 'trap "" INT TERM; TMPDIR=$outer_tmp "$check_tmp/rmtemp" "$check_tmp"' EXIT
    trap 'exit 130' INT
    trap 'exit 143' TERM
    export TMPDIR=$check_tmp
    GO111MODULE=off go build -o "$check_tmp/rmtemp" ./tools/rmtemp/main.go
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
    PYTHONDONTWRITEBYTECODE=1 python3 -c 'import json, sys; sys.path.insert(0, ".github/scripts"); from pr_body import shown; cases = json.load(open("testdata/prbody/shown.json")); bad = [c["body"] for c in cases if shown(c["body"]) != c["shown"]]; sys.exit(f"pr_body.py hides text unlike testdata/prbody/shown.json, which internal/jev/visible_test.go also checks: {bad}" if bad or not cases else 0)'
    for f in why-h1 why-code-span; do
        out=$(python3 .github/scripts/pr_body.py "testdata/prbody/$f.json") || { echo "pr_body.py must pass testdata/prbody/$f.json; it printed: $out" >&2; exit 1; }
    done
    for f in why-hint-only why-placeholder why-unclosed-comment why-tbd-na why-na-na why-tbd-tbd-tbd why-hex-entities why-hidden-markup why-todo why-url; do
        if out=$(python3 .github/scripts/pr_body.py "testdata/prbody/$f.json") || [[ "$out" != *"## Why needs at least"* ]]; then
            echo "pr_body.py must fail testdata/prbody/$f.json because ## Why holds no real text; it printed: $out" >&2
            exit 1
        fi
    done
    for want in testdata/prbody/*.out; do
        body=${want%.out}.json
        got=$(python3 .github/scripts/pr_body.py "$body" && echo "exit 0" || echo "exit $?")
        if [ "$got" != "$(cat "$want")" ]; then
            printf 'pr_body.py on %s printed:\n%s\n%s expects:\n' "$body" "$got" "$want" >&2
            cat "$want" >&2
            exit 1
        fi
    done
    for want in testdata/protected/*.labels; do
        if ! got=$(python3 .github/scripts/protected.py "${want%.labels}.ndjson" .github/protected-paths.txt) || [ "$got" != "$(cat "$want")" ]; then
            echo "protected.py labels ${want%.labels}.ndjson [${got//$'\n'/ }]; $want expects [$(tr '\n' ' ' < "$want")]" >&2
            exit 1
        fi
    done
    for want in testdata/protected/*.comment; do
        [ -e "$want" ] || continue
        got=$(mktemp)
        python3 .github/scripts/protected.py --comment "$got" "${want%.comment}.ndjson" .github/protected-paths.txt > /dev/null
        if ! cmp -s "$got" "$want"; then
            echo "protected.py's comment on ${want%.comment}.ndjson differs from $want:" >&2
            diff "$want" "$got" >&2 || true
            rm -f "$got"
            exit 1
        fi
        rm -f "$got"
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
    HOME="$test_home" VERCEL_CLI=/usr/bin/false PATH="$test_path" go run ./tools/mutate -tags verify
    echo "just check passed"

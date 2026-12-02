#!/usr/bin/env bash
# Usage: check_on_main.sh <main> <pr-head> [dir]
# Merges the pull request head into main in a worktree, puts back main's check tooling, and runs just check there.
# Given dir, it leaves the merged worktree in dir and does not run just check.
set -euo pipefail
tooling=(justfile .golangci.yml .github internal/lint)
main=$(git rev-parse --verify "$1^{commit}")
head=$(git rev-parse --verify "$2^{commit}")
dir=${3:-}
if [ -z "$dir" ]; then
    dir=$(mktemp -d)
    trap 'git worktree remove --force "$dir" 2>/dev/null || rm -rf "$dir"' EXIT
fi
git worktree add --quiet --detach "$dir" "$main"
if ! git -C "$dir" -c user.name=check-on-main -c user.email=check-on-main@localhost merge --quiet --no-edit "$head"; then
    echo "check-on-main: merge conflict between ${head:0:7} and main ${main:0:7}; merge main into the branch" >&2
    exit 1
fi
git -C "$dir" restore --source="$main" --staged --worktree -- "${tooling[@]}"
echo "check-on-main: ${head:0:7} merged into main ${main:0:7}, with main's ${tooling[*]}"
if [ -z "${3:-}" ]; then
    cd "$dir"
    just check
fi

#!/usr/bin/env bash
# Usage: check_on_main.sh <main> <pr-head>
# Merges the pull request head into main in a throwaway worktree and runs just check there.
set -euo pipefail
main=$(git rev-parse --verify "$1^{commit}")
head=$(git rev-parse --verify "$2^{commit}")
dir=$(mktemp -d)
trap 'git worktree remove --force "$dir" 2>/dev/null || rm -rf "$dir"' EXIT
git worktree add --quiet --detach "$dir" "$main"
cd "$dir"
if ! git -c user.name=check-on-main -c user.email=check-on-main@localhost merge --quiet --no-edit "$head"; then
    echo "check-on-main: ${head:0:7} conflicts with main ${main:0:7}; rebase onto main" >&2
    exit 1
fi
echo "check-on-main: running just check on ${head:0:7} merged into main ${main:0:7}"
just check

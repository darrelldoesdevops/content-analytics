#!/usr/bin/env bash
# Usage: check_on_main.sh <main> <pr-head>                 merge in a throwaway worktree, then both checks below
#        check_on_main.sh merge <main> <pr-head> <dir>     merge the pull request head into main, in dir
#        check_on_main.sh check main|pr <main> <dir>       just check in dir with main's or the pull request's check tooling
# just check runs first with main's check tooling, so a pull request cannot switch its own checks off.
# It runs again with the pull request's tooling when that differs, so a check the pull request adds still counts (#81).
# The tooling includes the fixtures that only test it, so main's rules run on main's fixtures and the pull request's on its own (#129).
# Before main's tooling goes back, main's run looks for tracked files that .gitignore covers in the whole merged tree,
# so credentials the pull request hides in a tooling folder still fail (#129).
set -euo pipefail
export GIT_NO_REPLACE_OBJECTS=1
tooling=(justfile .golangci.yml .github internal/lint tools/mutate tools/rmtemp testdata/protected testdata/prbody)

merge() {
    local main head
    main=$(git rev-parse --verify "$1^{commit}")
    head=$(git rev-parse --verify "$2^{commit}")
    git worktree add --quiet --detach "$3" "$main"
    if ! git -C "$3" -c user.name=check-on-main -c user.email=check-on-main@localhost merge --quiet --no-edit "$head"; then
        echo "check-on-main: merge conflict between ${head:0:7} and main ${main:0:7}; merge main into the branch" >&2
        exit 1
    fi
    echo "check-on-main: ${head:0:7} merged into main ${main:0:7}"
}

check() {
    local source=HEAD whose="the pull request's" ignored
    if [ "$1" = main ]; then
        source=$2 whose="main's"
        ignored=$(git -C "$3" ls-files --cached --ignored --exclude-per-directory=.gitignore)
        if [ -n "$ignored" ]; then
            echo "check-on-main: tracked files match .gitignore (credentials, Chrome profile or data/); untrack them with git rm --cached:" >&2
            echo "$ignored" >&2
            exit 1
        fi
    elif git -C "$3" diff --quiet "$2" HEAD -- "${tooling[@]}"; then
        echo "check-on-main: the pull request keeps main's ${tooling[*]}; nothing more to check"
        return
    fi
    git -C "$3" restore --source="$source" --staged --worktree -- "${tooling[@]}"
    echo "check-on-main: just check with $whose ${tooling[*]}"
    (cd "$3" && just check)
}

case $1 in
    merge | check)
        "$@"
        ;;
    *)
        dir=$(mktemp -d)
        trap 'git worktree remove --force "$dir" 2>/dev/null || rm -rf "$dir"' EXIT
        main=$(git rev-parse --verify "$1^{commit}")
        merge "$main" "$2" "$dir"
        check main "$main" "$dir"
        check pr "$main" "$dir"
        ;;
esac

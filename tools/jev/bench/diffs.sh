#!/usr/bin/env bash
# Writes each case's diff to DIR/NAME.diff from the commits CASES pins.
# DIR must not exist yet. Usage: diffs.sh CASES DIR
set -euo pipefail
cases=$1 dir=$2
mkdir "$dir"
jq -r '[.[].diffs[] | .base, .head] | unique | .[]' "$cases" | xargs git fetch --quiet --no-tags origin
jq -r '.[] | .name as $n | .diffs[] | [$n, .base, .head, ((.paths // []) | join(" "))] | @tsv' "$cases" |
  while IFS=$'\t' read -r name base head paths; do
    # shellcheck disable=SC2086
    git diff --no-color --no-ext-diff "$base" "$head" -- $paths >>"$dir/$name.diff"
  done
for f in "$dir"/*.diff; do
  printf '%s %s bytes\n' "$(basename "$f")" "$(wc -c <"$f" | tr -d ' ')"
done

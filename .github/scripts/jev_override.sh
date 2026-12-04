#!/usr/bin/env bash
# Decides whether Darrell's jev-override label covers the pull request's head
# commit HEAD, and writes override=true or removed=true to GITHUB_OUTPUT.
# New commits remove the label: a synchronize run's first attempt removes it,
# and an edited run removes it when it was set before HEAD first reached
# GitHub (the earliest workflow run for HEAD), since an edit can cancel the
# push run before that run removed it. A re-run keeps the label.
set -euo pipefail
label=jev-override
gh api "repos/$REPO/issues/$PR/labels" --jq '.[].name' | grep -qx "$label" || exit 0
stale=false
case "$ACTION" in
  synchronize)
    [ "$ATTEMPT" = 1 ] && stale=true
    ;;
  edited)
    labeled_at=$(gh api --paginate "repos/$REPO/issues/$PR/events" \
      --jq ".[] | select(.event == \"labeled\" and .label.name == \"$label\") | .created_at" | sort | tail -n 1)
    head_seen=$(gh api --paginate "repos/$REPO/actions/runs?head_sha=$HEAD&per_page=100" \
      --jq '.workflow_runs[].created_at' | sort | head -n 1)
    if [ -z "$labeled_at" ] || [ -z "$head_seen" ] || [[ "$labeled_at" < "$head_seen" ]]; then
      stale=true
    fi
    ;;
esac
if [ "$stale" = true ]; then
  gh api -X DELETE "repos/$REPO/issues/$PR/labels/$label" --silent
  echo "removed=true" >> "$GITHUB_OUTPUT"
else
  echo "override=true" >> "$GITHUB_OUTPUT"
fi

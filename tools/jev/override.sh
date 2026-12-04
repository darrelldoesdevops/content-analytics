#!/usr/bin/env bash
# Decides whether Darrell's jev-override label covers the pull request's head
# commit HEAD, and writes override=true or removed=true to GITHUB_OUTPUT.
# The label covers HEAD only when it was set after HEAD became the head: the
# latest jev run for HEAD started by opened, synchronize or reopened, named
# by the workflow's run-name. This holds for every action and attempt, so an
# edit that cancels a push run, a re-run, a reopen and a force-push back to
# an older commit all remove an older label.
set -euo pipefail
label=jev-override
gh api "repos/$REPO/issues/$PR/labels" --jq '.[].name' | grep -qx "$label" || exit 0
labeled_at=$(gh api --paginate "repos/$REPO/issues/$PR/events" \
  --jq ".[] | select(.event == \"labeled\" and .label.name == \"$label\") | .created_at" | sort | tail -n 1)
head_at=$(gh api --paginate "repos/$REPO/actions/workflows/jev.yml/runs?head_sha=$HEAD&event=pull_request&per_page=100" \
  --jq ".workflow_runs[] | select(.display_title as \$t | [\"opened\", \"synchronize\", \"reopened\"] | any(\"jev \" + . + \" #$PR\" == \$t)) | .created_at" | sort | tail -n 1)
if [ -n "$head_at" ] && [[ "$labeled_at" > "$head_at" ]]; then
  echo "override=true" >> "$GITHUB_OUTPUT"
else
  gh api -X DELETE "repos/$REPO/issues/$PR/labels/$label" --silent
  echo "removed=true" >> "$GITHUB_OUTPUT"
fi

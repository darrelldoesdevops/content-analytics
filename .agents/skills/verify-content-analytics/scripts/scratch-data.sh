#!/usr/bin/env bash
# Makes a throwaway data repo for verification: RUN_DIR/remote.git (bare, stands in
# for GitHub) and RUN_DIR/data (its clone, ignoring store.sqlite like the real one).
# Prints the data path. Never point this at the real data/.
set -euo pipefail

run_dir=${1:?usage: scratch-data.sh RUN_DIR}
if [ -e "$run_dir/data" ]; then
	echo "$run_dir/data already exists; pick a new RUN_DIR" >&2
	exit 1
fi
mkdir -p "$run_dir"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
git init --quiet --bare -b main "$run_dir/remote.git"
git clone --quiet "$run_dir/remote.git" "$run_dir/seed" 2>/dev/null
printf 'store.sqlite\nstore.sqlite-*\n' >"$run_dir/seed/.gitignore"
git -C "$run_dir/seed" add .gitignore
git -C "$run_dir/seed" -c user.name=verify -c user.email=verify@example.com commit --quiet -m seed
git -C "$run_dir/seed" push --quiet origin HEAD:main
rm -rf "$run_dir/seed"
git clone --quiet "$run_dir/remote.git" "$run_dir/data"
git -C "$run_dir/data" config user.name verify
git -C "$run_dir/data" config user.email verify@example.com
echo "$run_dir/data"

#!/usr/bin/env bash
# Installs, removes or renders the LaunchAgent that starts `ca pass` once a day.
#   launchd/install.sh           build ca, write the agent to ~/Library/LaunchAgents and load it
#   launchd/install.sh remove    unload the agent and delete it
#   launchd/install.sh render F  write the filled-in plist to F and lint it; loads nothing
set -euo pipefail

label=com.darrelldoesdevops.content-analytics.pass
repo=$(cd "$(dirname "$0")/.." && pwd)
template="$repo/launchd/$label.plist"
agent="$HOME/Library/LaunchAgents/$label.plist"
bin_dir="$HOME/Library/Application Support/content-analytics"
log="$HOME/Library/Logs/content-analytics-pass.log"
domain="gui/$(id -u)"

render() {
	sed -e "s|__CA__|$bin_dir/ca|" \
		-e "s|__DATA__|$repo/data|" \
		-e "s|__REPO__|$repo|" \
		-e "s|__LOG__|$log|g" \
		"$template" >"$1"
	plutil -lint "$1"
}

case "${1:-install}" in
install)
	if [ ! -d "$repo/data/.git" ]; then
		echo "$repo/data is not a clone of the data repo; run just setup first" >&2
		exit 1
	fi
	mkdir -p "$bin_dir" "$(dirname "$agent")" "$(dirname "$log")"
	(cd "$repo" && go build -o "$bin_dir/ca" ./cmd/ca)
	render "$agent"
	echo "loading the agent runs one ca pass right away (RunAtLoad), then at login and at 9:00, 12:00, 15:00, 18:00 and 21:00"
	launchctl bootout "$domain/$label" 2>/dev/null || true
	launchctl bootstrap "$domain" "$agent"
	echo "installed $agent; the first pass each day is the full pass, later slots only retry and catch late Check-ins; log: $log"
	;;
remove)
	launchctl bootout "$domain/$label" 2>/dev/null || true
	rm -f "$agent"
	echo "removed $agent"
	;;
render)
	render "${2:?render needs an output file}"
	;;
*)
	echo "usage: launchd/install.sh [install|remove|render FILE]" >&2
	exit 2
	;;
esac

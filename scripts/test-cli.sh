#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
export AGENTFORGE_HOME="$root" AGENTFORGE_CONFIG_DIR="$tmp/config"
cd "$root"; go build -o "$tmp/af" ./cmd/agentforge
af="$tmp/af"
[[ $("$af" version) == '0.5.1' ]]
"$af" doctor
"$af" init --blueprint ai-agent "$tmp/project with spaces" >/dev/null
"$af" list | grep 'project with spaces'
"$af" status 'project with spaces' >/dev/null
"$af" validate 'project with spaces'
"$af" resume 'project with spaces' | grep 'Reconcile'
"$af" checkpoint --note 'Tests not run' 'project with spaces'
"$af" sync 'project with spaces' >/dev/null
"$af" register --name alternate "$tmp/project with spaces"
if "$af" checkpoint 'project with spaces'; then exit 1; fi
if "$af" init --name alternate "$tmp/other"; then exit 1; fi
rm "$tmp/project with spaces/.project/STATE.md"
if "$af" validate alternate; then exit 1; fi
printf 'CLI smoke tests passed\n'

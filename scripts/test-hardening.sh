#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
export AGENTFORGE_HOME="$root" AGENTFORGE_CONFIG_DIR="$tmp/config"
cd "$root"; go build -o "$tmp/af" ./cmd/agentforge
af="$tmp/af"
"$af" init --name demo "$tmp/project" >/dev/null
for n in 1 2 3 4 5; do "$af" register --name "p$n" "$tmp/project" & done
wait
for n in 1 2 3 4 5; do "$af" list | grep "p$n"; done
"$af" task add --project demo --id A --title Test --check 'echo evidence'
"$af" task verify --project demo --id A
 grep -l evidence "$tmp/project/.project/evidence/"*.log
"$af" context reconcile --project demo
 grep 'agentforge:begin' "$tmp/project/.project/STATE.md"
"$af" context reconcile --project demo
 test "$(grep -c 'agentforge:begin' "$tmp/project/.project/STATE.md")" = 1
"$af" skills upgrade --project demo >/dev/null
 test -s "$tmp/project/.project/skills-manifest.json"

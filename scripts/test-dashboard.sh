#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp=$(mktemp -d); pid=''; trap 'if [[ -n "$pid" ]]; then kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; fi; rm -rf "$tmp"' EXIT
export AGENTFORGE_HOME="$root" AGENTFORGE_CONFIG_DIR="$tmp/config"
cd "$root"; go build -o "$tmp/af" ./cmd/agentforge
"$tmp/af" init --name Demo "$tmp/demo" >/dev/null
"$tmp/af" task add --project Demo --id D-1 --title Demo --check 'true'
"$tmp/af" dashboard --port 0 > "$tmp/server" 2>&1 & pid=$!
for i in $(seq 1 100); do if grep -q 'Open locally:' "$tmp/server"; then break; fi; sleep .1; done
url=$(sed -n 's/^Open locally: //p' "$tmp/server"); base=${url%/#*}; token=${url##*#}
[[ -n "$token" && "$base" == http://127.0.0.1:* ]]
[[ $(curl -s -o /dev/null -w '%{http_code}' "$base/api") == 401 ]]
curl -fsS -c "$tmp/cookies" -H "Origin: $base" --data "token=$token" "$base/login"
curl -fsS -b "$tmp/cookies" "$base/api" | grep 'D-1'
curl -fsS "$base/" | grep 'Engineering Control Center'
echo 'Dashboard HTTP integration passed'

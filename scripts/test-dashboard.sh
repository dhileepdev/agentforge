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
url=$(sed -n 's/^Open locally: //p' "$tmp/server")
if [[ -z "$url" ]]; then cat "$tmp/server" >&2; exit 1; fi
base=${url%/#*}; token=${url##*#}
[[ -n "$token" && "$base" == http://127.0.0.1:* ]]
[[ $(curl -s -o /dev/null -w '%{http_code}' "$base/api") == 401 ]]
curl -fsS -c "$tmp/cookies" -H "Origin: $base" --data "token=$token" "$base/login"
curl -fsS -b "$tmp/cookies" "$base/api" | grep 'D-1'
html=$(curl -fsS "$base/"); css=$(curl -fsS "$base/style.css"); app=$(curl -fsS "$base/app.js")
[[ "$html" == *'Engineering Control Center'* && "$html" == *'id="project-filter"'* && "$html" == *'id="run-filter"'* && "$html" == *'id="status-filter"'* && "$html" == *'id="run-pages"'* && "$html" == *'aria-live="polite"'* ]]
[[ "$css" == *'data-theme=dark'* && "$css" == *'max-width:700px'* ]]
[[ "$app" == *'function renderRuns'* && "$app" == *'pageSize=10'* && "$app" == *'agentforge-theme'* && "$app" == *'r.provider_spec?.capabilities'* && "$app" == *'r.metered_approved'* && "$app" == *'may incur usage charges'* && "$app" == *'allow-metered'* ]]
echo 'Dashboard HTTP integration passed'
csrf=$(curl -fsS -b "$tmp/cookies" "$base/api" | sed -n 's/.*"csrf":"\([a-f0-9]*\)".*/\1/p')
[[ ${#csrf} == 64 ]]
[[ $(curl -s -o /dev/null -w '%{http_code}' -H "Origin: $base" --data "token=$token" "$base/login") == 403 ]]
curl -fsS -b "$tmp/cookies" -c "$tmp/rotated" -H "Origin: $base" --data "csrf=$csrf" "$base/rotate"
[[ $(curl -s -o /dev/null -w '%{http_code}' -b "$tmp/cookies" "$base/api") == 401 ]]
csrf=$(curl -fsS -b "$tmp/rotated" "$base/api" | sed -n 's/.*"csrf":"\([a-f0-9]*\)".*/\1/p')
curl -fsS -b "$tmp/rotated" -H "Origin: $base" --data "csrf=$csrf" "$base/logout"
[[ $(curl -s -o /dev/null -w '%{http_code}' -b "$tmp/rotated" "$base/api") == 401 ]]
echo 'Session lifecycle integration passed'

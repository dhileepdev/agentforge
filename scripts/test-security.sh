#!/usr/bin/env bash
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
export AGENTFORGE_HOME="$root" AGENTFORGE_CONFIG_DIR="$tmp/config"
cd "$root"; go build -o "$tmp/af" ./cmd/agentforge
af="$tmp/af"; p="$tmp/project"
"$af" init --name demo "$p" >/dev/null
git -C "$p" config user.name Test; git -C "$p" config user.email test@example.invalid
"$af" task add --project demo --id A --title Test --check 'test -f feature'
git -C "$p" add .; git -C "$p" commit -qm baseline
id=$("$af" run plan --project demo --task A --prompt 'create feature')
if "$af" run plan --project demo --task A --prompt duplicate; then exit 1; fi
if "$af" run start --id "$id"; then exit 1; fi
if "$af" run approve --id "$id"; then exit 1; fi
"$af" run approve --id "$id" --yes
"$af" run start --id "$id"
w="$tmp/config/runs/$id/worktree"
touch "$w/feature"; git -C "$w" add feature; git -C "$w" commit -qm feature
"$af" run submit --id "$id"
if "$af" run merge --id "$id" --yes; then exit 1; fi
"$af" run verify --id "$id"
log="$tmp/config/runs/$id/verify.log"
cp "$log" "$tmp/original"
printf tamper >> "$log"
if "$af" run merge --id "$id" --yes; then exit 1; fi
cp "$tmp/original" "$log"
"$af" run review --id "$id"
if "$af" run merge --id "$id"; then exit 1; fi
"$af" run merge --id "$id" --yes
test -f "$p/feature"
"$af" run cleanup --id "$id" --yes
test ! -d "$w"
"$af" run list | grep merged
"$af" task verify --project demo --id A

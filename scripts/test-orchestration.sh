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
planned=$("$af" run show --id "$id")
revision=$(printf '%s\n' "$planned" | sed -n 's/^[[:space:]]*"Revision": "\([a-f0-9]*\)".*/\1/p')
test "${#revision}" = 64
if "$af" run start --id "$id"; then exit 1; fi
if "$af" run approve --id "$id"; then exit 1; fi
if "$af" run approve --id "$id" --yes --revision "$(printf '0%.0s' {1..64})"; then exit 1; fi
"$af" run approve --id "$id" --yes --revision "$revision"
approved=$("$af" run show --id "$id")
revision=$(printf '%s\n' "$approved" | sed -n 's/^[[:space:]]*"Revision": "\([a-f0-9]*\)".*/\1/p')
"$af" run start --id "$id" --revision "$revision"
w="$tmp/config/runs/$id/worktree"
touch "$w/feature"; git -C "$w" add feature; git -C "$w" commit -qm feature
"$af" run submit --id "$id"
if "$af" run merge --id "$id" --yes; then exit 1; fi
"$af" run verify --id "$id"
"$af" run review --id "$id"
if "$af" run merge --id "$id"; then exit 1; fi
verified=$("$af" run show --id "$id")
revision=$(printf '%s\n' "$verified" | sed -n 's/^[[:space:]]*"Revision": "\([a-f0-9]*\)".*/\1/p')
candidate=$(printf '%s\n' "$verified" | sed -n 's/^[[:space:]]*"Candidate": "\([a-f0-9]*\)",$/\1/p')
"$af" run merge --id "$id" --yes --revision "$revision" --candidate "$candidate"
test -f "$p/feature"
"$af" run list | grep merged
"$af" task verify --project demo --id A
"$af" task add --project demo --id B --title Metered --check true
git -C "$p" add .project/tasks.json .project/evidence; git -C "$p" commit -qm "record verified task and metered task"
test -z "$(git -C "$p" status --porcelain --untracked-files=all)"
metered_id=$("$af" run plan --project demo --task B --provider codex --prompt 'metered provider approval test')
metered_planned=$("$af" run show --id "$metered_id")
metered_revision=$(printf '%s\n' "$metered_planned" | sed -n 's/^[[:space:]]*"Revision": "\([a-f0-9]*\)".*/\1/p')
if "$af" run approve --id "$metered_id" --yes --revision "$metered_revision"; then exit 1; fi
if "$af" run start --id "$metered_id" --allow-metered; then exit 1; fi
"$af" run approve --id "$metered_id" --yes --revision "$metered_revision" --allow-metered
"$af" run show --id "$metered_id" | grep '"metered_approved": true'

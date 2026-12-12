#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
for f in "$root"/scripts/*.sh; do bash -n "$f"; done
for b in cli-tool ai-agent web-app automation developer-platform infrastructure; do
 p="$tmp/$b project"; "$root/scripts/new-project.sh" "$p" "$b" >/dev/null
 "$root/scripts/validate-context.sh" "$p" >/dev/null
 printf 'existing instructions\n' > "$p/AGENTS.md"
 "$root/scripts/bootstrap.sh" "$p" "$b" >/dev/null
 grep -qx 'existing instructions' "$p/AGENTS.md"
 [[ $(find "$p/.agents/skills" -name SKILL.md | wc -l | tr -d ' ') == 8 ]]
 "$root/scripts/sync-skills.sh" "$p" >/dev/null
 done
if "$root/scripts/bootstrap.sh" "$tmp/invalid" invalid >/dev/null 2>&1; then exit 1; fi
echo 'PASS: shell syntax, six blueprints, context validation, existing instructions preserved, skill sync, invalid blueprint rejection.'

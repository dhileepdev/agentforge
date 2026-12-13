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
 [[ "$(head -n 1 "$p/AGENTS.md")" == 'existing instructions' ]]
 "$root/scripts/validate-context.sh" "$p" >/dev/null
 printf '\nweakened policy\n' >> "$p/.agentforge/PROJECT_GUARDRAILS.md"
 if "$root/scripts/validate-context.sh" "$p" >/dev/null 2>&1; then echo 'modified guardrail policy passed validation' >&2; exit 1; fi
 before="$(wc -c < "$p/AGENTS.md")"
 "$root/scripts/bootstrap.sh" "$p" "$b" >/dev/null
 after="$(wc -c < "$p/AGENTS.md")"
 [[ "$before" == "$after" ]]
 "$root/scripts/validate-context.sh" "$p" >/dev/null
 cp "$root/internal/guardrails/INSTRUCTION_BLOCK.md" "$p/GEMINI.md"
 before="$(wc -c < "$p/GEMINI.md")"
 "$root/scripts/bootstrap.sh" "$p" "$b" >/dev/null
 after="$(wc -c < "$p/GEMINI.md")"
 [[ "$before" == "$after" ]]
 "$root/scripts/validate-context.sh" "$p" >/dev/null
 [[ $(find "$p/.agents/skills" -name SKILL.md | wc -l | tr -d ' ') == 8 ]]
 "$root/scripts/sync-skills.sh" "$p" >/dev/null
 done
if "$root/scripts/bootstrap.sh" "$tmp/invalid" invalid >/dev/null 2>&1; then exit 1; fi
mkdir -p "$tmp/symlink-project" "$tmp/outside"
ln -s "$tmp/outside" "$tmp/symlink-project/.agentforge"
if "$root/scripts/bootstrap.sh" "$tmp/symlink-project" cli-tool >/dev/null 2>&1; then echo 'bootstrap accepted symlinked policy directory' >&2; exit 1; fi
[[ ! -e "$tmp/outside/PROJECT_GUARDRAILS.md" ]]
echo 'PASS: shell syntax, six blueprints, context validation, existing instructions preserved, skill sync, invalid blueprint rejection.'

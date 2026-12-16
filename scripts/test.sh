#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
expected_skill_count="$(find "$root/skills" -name SKILL.md | wc -l | tr -d '[:space:]')"
for f in "$root"/scripts/*.sh; do bash -n "$f"; done
bash "$root/scripts/test-install-release.sh"
formula_checksums="$tmp/formula-checksums.txt"
for platform in darwin_arm64 darwin_amd64 linux_arm64 linux_amd64; do
 printf '%064d  agentforge_0.5.2_%s.tar.gz\n' 0 "$platform" >> "$formula_checksums"
done
bash "$root/scripts/test-homebrew-formula.sh" 0.5.2 "$formula_checksums"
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
 actual_skill_count="$(find "$p/.agents/skills" -name SKILL.md | wc -l | tr -d '[:space:]')"
 if [[ "$actual_skill_count" != "$expected_skill_count" ]]; then
  echo "unexpected installed skill count for $b: got $actual_skill_count, want $expected_skill_count" >&2
  exit 1
 fi
 [[ -f "$p/.agents/skills/agent-planner/SKILL.md" ]]
 [[ -f "$p/.claude/skills/agent-planner/SKILL.md" ]]
 [[ -f "$p/.cursor/skills/agent-planner/SKILL.md" ]]
 [[ -f "$p/.gemini/skills/agent-planner/SKILL.md" ]]
 [[ -f "$p/.opencode/skills/agent-planner/SKILL.md" ]]
 [[ -f "$p/.opencode/AGENTS.md" && -f "$p/.opencode/skills/agentforge-guardrails/SKILL.md" ]]
 rm "$p/.opencode/skills/agent-planner/SKILL.md"
 if "$root/scripts/validate-context.sh" "$p" >/dev/null 2>&1; then echo 'project missing required agent planner skill passed validation' >&2; exit 1; fi
 "$root/scripts/bootstrap.sh" "$p" "$b" >/dev/null
 "$root/scripts/validate-context.sh" "$p" >/dev/null
 sed 's/stop if it fails/ignore failures/' "$p/.opencode/skills/agentforge-guardrails/SKILL.md" > "$tmp/opencode-skill"
 mv "$tmp/opencode-skill" "$p/.opencode/skills/agentforge-guardrails/SKILL.md"
 "$root/scripts/bootstrap.sh" "$p" "$b" >/dev/null
 "$root/scripts/validate-context.sh" "$p" >/dev/null
 "$root/scripts/sync-skills.sh" "$p" >/dev/null
 done
if "$root/scripts/bootstrap.sh" "$tmp/invalid" invalid >/dev/null 2>&1; then exit 1; fi
mkdir -p "$tmp/symlink-project" "$tmp/outside"
ln -s "$tmp/outside" "$tmp/symlink-project/.agentforge"
if "$root/scripts/bootstrap.sh" "$tmp/symlink-project" cli-tool >/dev/null 2>&1; then echo 'bootstrap accepted symlinked policy directory' >&2; exit 1; fi
[[ ! -e "$tmp/outside/PROJECT_GUARDRAILS.md" ]]
mkdir -p "$tmp/sync-project" "$tmp/sync-outside"
ln -s "$tmp/sync-outside" "$tmp/sync-project/.opencode"
if "$root/scripts/sync-skills.sh" "$tmp/sync-project" >/dev/null 2>&1; then echo 'skill sync accepted symlinked OpenCode directory' >&2; exit 1; fi
[[ ! -e "$tmp/sync-outside/skills" ]]
echo 'PASS: shell syntax, six blueprints, context validation, existing instructions preserved, skill sync, invalid blueprint rejection.'

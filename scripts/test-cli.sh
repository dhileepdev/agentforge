#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
export AGENTFORGE_HOME="$root" AGENTFORGE_CONFIG_DIR="$tmp/config"
cd "$root"; go build -o "$tmp/af" ./cmd/agentforge
af="$tmp/af"
[[ $("$af" version) == '0.5.1' ]]
"$af" --help | grep -F 'Commands:' >/dev/null
"$af" | grep -F 'agentforge <command> [options]' >/dev/null
"$af" run --help | grep -F -- '--revision' >/dev/null
"$af" doctor
"$af" init --blueprint ai-agent "$tmp/project with spaces" >/dev/null
[[ -s "$tmp/project with spaces/docs/IDEA.md" && -s "$tmp/project with spaces/docs/AGENT_PLAN.md" ]]
[[ -s "$tmp/project with spaces/.agentforge/prompts/plan-agents-from-idea.md" ]]
for skill_dir in .agents .claude .cursor .gemini .opencode; do
 [[ -s "$tmp/project with spaces/$skill_dir/skills/agent-planner/SKILL.md" ]]
done
"$af" list | grep 'project with spaces'
"$af" status 'project with spaces' >/dev/null
"$af" validate 'project with spaces'
printf '\nweakened\n' >> "$tmp/project with spaces/.agentforge/PROJECT_GUARDRAILS.md"
if "$af" validate 'project with spaces'; then echo 'modified policy passed CLI validation' >&2; exit 1; fi
"$af" init --blueprint ai-agent "$tmp/project with spaces" >/dev/null
sed 's/Run `agentforge validate`/Run `agentforge skip`/' "$tmp/project with spaces/AGENTS.md" > "$tmp/AGENTS.modified"
mv "$tmp/AGENTS.modified" "$tmp/project with spaces/AGENTS.md"
if "$af" validate 'project with spaces'; then echo 'modified managed instructions passed CLI validation' >&2; exit 1; fi
"$af" init --blueprint ai-agent "$tmp/project with spaces" >/dev/null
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

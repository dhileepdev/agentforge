#!/usr/bin/env bash
set -euo pipefail
if [[ $# != 1 || ! -f "$1" ]]; then
  echo 'Usage: test-release-archive.sh ARCHIVE.tar.gz' >&2
  exit 2
fi
archive="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/agentforge-archive-test.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT
export AGENTFORGE_CONFIG_DIR="$tmp/config"
listing="$tmp/archive.list"
tar -tzf "$archive" > "$listing"
for required in agentforge AGENTS.md internal/guardrails/PROJECT_GUARDRAILS.md scripts/bootstrap.sh scripts/sync-skills.sh prompts/plan-agents-from-idea.md skills/agent-planner/SKILL.md standards/SECURITY.md templates/persistence/docs/IDEA.md; do
  if ! awk -v required="$required" '$0 == required { found=1 } END { exit !found }' "$listing"; then
    echo "Release archive is missing required toolkit file: $required" >&2
    exit 1
  fi
done
stage="$tmp/stage"
mkdir "$stage"
tar -xzf "$archive" -C "$stage"
chmod 755 "$stage/agentforge"
unset AGENTFORGE_HOME || true
version="$("$stage/agentforge" version)"
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+(-SNAPSHOT-[[:alnum:]]+)?$ ]]; then
  echo "Release archive contains an invalid version: $version" >&2
  exit 1
fi
"$stage/agentforge" doctor >/dev/null
"$stage/agentforge" init --blueprint ai-agent "$tmp/initialized-project" >/dev/null
"$stage/agentforge" validate "$tmp/initialized-project" >/dev/null
[[ -s "$tmp/initialized-project/docs/AGENT_PLAN.md" ]]
[[ -s "$tmp/initialized-project/.opencode/skills/agent-planner/SKILL.md" ]]
echo "PASS: release archive $version carries its resources and initializes a valid project."

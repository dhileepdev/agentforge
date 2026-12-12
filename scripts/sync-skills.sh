#!/usr/bin/env bash
set -euo pipefail
[[ $# -eq 1 ]] || { echo 'Usage: sync-skills.sh PROJECT_DIR' >&2; exit 2; }
root="$(cd "$(dirname "$0")/.." && pwd)"
for dir in .agents .claude .cursor .gemini; do
 for skill in "$root"/skills/*; do
  dst="$1/$dir/skills/$(basename "$skill")/SKILL.md"
  mkdir -p "$(dirname "$dst")"
  if [[ -e "$dst" || -L "$dst" ]]; then diff -q "$skill/SKILL.md" "$dst" || true; else cp -n "$skill/SKILL.md" "$dst"; fi
 done
done
echo 'Existing skills preserved; review differences manually.'

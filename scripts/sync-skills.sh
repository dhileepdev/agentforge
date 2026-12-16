#!/usr/bin/env bash
set -euo pipefail
[[ $# -eq 1 ]] || { echo 'Usage: sync-skills.sh PROJECT_DIR' >&2; exit 2; }
root="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$1"
project="$(cd "$1" && pwd -P)"
for dir in .agents .claude .cursor .gemini .opencode; do
 for skill in "$root"/skills/*; do
  dst="$project/$dir/skills/$(basename "$skill")/SKILL.md"
  current="$project"
  for part in "$dir" skills "$(basename "$skill")"; do
   current="$current/$part"
   if [[ -L "$current" ]]; then echo "Refusing symlinked skill directory: $current" >&2; exit 1; fi
   if [[ -e "$current" && ! -d "$current" ]]; then echo "Refusing non-directory skill path: $current" >&2; exit 1; fi
   [[ -d "$current" ]] || mkdir "$current"
  done
  if [[ -L "$dst" ]]; then echo "Refusing symlinked skill file: $dst" >&2; exit 1; fi
  if [[ -e "$dst" || -L "$dst" ]]; then diff -q "$skill/SKILL.md" "$dst" || true; else cp -n "$skill/SKILL.md" "$dst"; fi
 done
done
echo 'Existing skills preserved; review differences manually.'

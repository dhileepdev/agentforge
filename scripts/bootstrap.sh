#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
[[ $# -ge 1 && $# -le 2 ]] || { echo 'Usage: bootstrap.sh PROJECT_DIR [blueprint]' >&2; exit 2; }
TARGET="$1"; BLUEPRINT="${2:-web-app}"
case "$BLUEPRINT" in cli-tool|ai-agent|web-app|automation|developer-platform|infrastructure) ;; *) echo 'Unknown blueprint' >&2; exit 2;; esac
mkdir -p "$TARGET"; TARGET="$(cd "$TARGET" && pwd)"
copy_new() {
 local src="$1" dst="$2"
 if [[ -e "$dst" || -L "$dst" ]]; then echo "KEEP $dst"; return; fi
 mkdir -p "$(dirname "$dst")"; cp -n "$src" "$dst"; echo "ADD $dst"
}
copy_tree() {
 local src="$1" dst="$2" f
 while IFS= read -r -d '' f; do copy_new "$f" "$dst/${f#"$src/"}"; done < <(find "$src" -type f -print0)
}
copy_new "$ROOT/AGENTS.md" "$TARGET/.agentforge/AGENTS.md"
copy_new "$ROOT/adapters/codex/AGENTS.md" "$TARGET/AGENTS.md"
copy_tree "$ROOT/templates/persistence" "$TARGET"
copy_tree "$ROOT/skills" "$TARGET/.agents/skills"
copy_tree "$ROOT/standards" "$TARGET/.agentforge/standards"
copy_tree "$ROOT/prompts" "$TARGET/.agentforge/prompts"
copy_new "$ROOT/templates/blueprints/$BLUEPRINT/BLUEPRINT.md" "$TARGET/.agentforge/BLUEPRINT.md"
for tool in claude cursor gemini; do copy_tree "$ROOT/adapters/$tool" "$TARGET"; done
for tool in .claude .cursor .gemini; do copy_tree "$ROOT/skills" "$TARGET/$tool/skills"; done
if ! git -C "$TARGET" rev-parse --is-inside-work-tree >/dev/null 2>&1; then git init "$TARGET"; fi
echo 'Review existing instructions and reconcile state before work. No consumer commit created.'

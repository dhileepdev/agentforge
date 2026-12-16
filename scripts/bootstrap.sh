#!/usr/bin/env bash
set -euo pipefail
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
[[ $# -ge 1 && $# -le 2 ]] || { echo 'Usage: bootstrap.sh PROJECT_DIR [blueprint]' >&2; exit 2; }
TARGET="$1"; BLUEPRINT="${2:-web-app}"
case "$BLUEPRINT" in cli-tool|ai-agent|web-app|automation|developer-platform|infrastructure) ;; *) echo 'Unknown blueprint' >&2; exit 2;; esac
mkdir -p "$TARGET"; TARGET="$(cd "$TARGET" && pwd -P)"
assert_safe_parents() {
 local dst="$1" rel part current="$TARGET"
 rel="${dst#"$TARGET"/}"
 IFS='/' read -r -a parts <<< "$rel"
 for ((i=0; i<${#parts[@]}-1; i++)); do
  part="${parts[$i]}"; current="$current/$part"
  if [[ -L "$current" ]]; then echo "Refusing symlinked project directory: $current" >&2; return 1; fi
  if [[ -e "$current" && ! -d "$current" ]]; then echo "Refusing non-directory project path: $current" >&2; return 1; fi
 done
}
copy_new() {
 local src="$1" dst="$2"
 assert_safe_parents "$dst"
 if [[ -e "$dst" || -L "$dst" ]]; then echo "KEEP $dst"; return; fi
 mkdir -p "$(dirname "$dst")"; cp -n "$src" "$dst"; echo "ADD $dst"
}
copy_tree() {
 local src="$1" dst="$2" f
 while IFS= read -r -d '' f; do copy_new "$f" "$dst/${f#"$src/"}"; done < <(find "$src" -type f -print0)
}
ensure_managed_instructions() {
 local dst="$1" dir tmp clean managed mode
 assert_safe_parents "$dst"
 dir="$(dirname "$dst")"; mkdir -p "$dir"
 if [[ -L "$dst" ]]; then echo "Refusing symlinked instruction file: $dst" >&2; return 1; fi
 tmp="$(mktemp "$dir/.agentforge-instructions.XXXXXX")"
 clean="$(mktemp "$dir/.agentforge-clean.XXXXXX")"
 managed="$(mktemp "$dir/.agentforge-managed.XXXXXX")"
 if [[ -e "$dst" ]]; then
  if [[ ! -f "$dst" ]]; then echo "Refusing non-regular instruction file: $dst" >&2; rm -f "$tmp" "$clean" "$managed"; return 1; fi
  if ! awk -v start='<!-- agentforge:managed-instructions:start -->' -v end='<!-- agentforge:managed-instructions:end -->' '
   $0 == start { if (inside) bad=1; inside=1; next }
   $0 == end { if (!inside) bad=1; inside=0; next }
   !inside { print }
   END { if (inside || bad) exit 2 }
  ' "$dst" > "$clean"; then
   echo "Malformed AgentForge instruction markers in $dst" >&2; rm -f "$tmp" "$clean" "$managed"; return 1
  fi
  awk -v start='<!-- agentforge:managed-instructions:start -->' -v end='<!-- agentforge:managed-instructions:end -->' '$0 == start { inside=1 } inside { print } $0 == end { inside=0 }' "$dst" > "$managed"
  if cmp -s "$ROOT/internal/guardrails/INSTRUCTION_BLOCK.md" "$managed"; then
   rm -f "$tmp" "$clean" "$managed"; echo "GUARD $dst"; return 0
  fi
  cat "$clean" > "$tmp"
  if [[ "$(uname -s)" == Darwin ]]; then mode="$(stat -f '%Lp' "$dst")"; else mode="$(stat -c '%a' "$dst")"; fi
  chmod "$mode" "$tmp"
 else
  : > "$tmp"
 fi
 printf '\n' >> "$tmp"
 cat "$ROOT/internal/guardrails/INSTRUCTION_BLOCK.md" >> "$tmp"
 mv "$tmp" "$dst"
 rm -f "$clean" "$managed"
 echo "GUARD $dst"
}
copy_new "$ROOT/AGENTS.md" "$TARGET/.agentforge/AGENTS.md"
copy_new "$ROOT/adapters/codex/AGENTS.md" "$TARGET/AGENTS.md"
copy_tree "$ROOT/templates/persistence" "$TARGET"
copy_tree "$ROOT/skills" "$TARGET/.agents/skills"
copy_tree "$ROOT/standards" "$TARGET/.agentforge/standards"
copy_tree "$ROOT/prompts" "$TARGET/.agentforge/prompts"
copy_new "$ROOT/templates/blueprints/$BLUEPRINT/BLUEPRINT.md" "$TARGET/.agentforge/BLUEPRINT.md"
for tool in claude cursor gemini; do copy_tree "$ROOT/adapters/$tool" "$TARGET"; done
copy_new "$ROOT/adapters/opencode/AGENTS.md" "$TARGET/.opencode/AGENTS.md"
copy_tree "$ROOT/adapters/opencode/skills" "$TARGET/.opencode/skills"
copy_tree "$ROOT/skills" "$TARGET/.opencode/skills"
for tool in .claude .cursor .gemini; do copy_tree "$ROOT/skills" "$TARGET/$tool/skills"; done
mkdir -p "$TARGET/.agentforge"
assert_safe_parents "$TARGET/.agentforge/PROJECT_GUARDRAILS.md"
if [[ -L "$TARGET/.agentforge/PROJECT_GUARDRAILS.md" ]]; then echo 'Refusing symlinked guardrail policy' >&2; exit 1; fi
if [[ -e "$TARGET/.agentforge/PROJECT_GUARDRAILS.md" && ! -f "$TARGET/.agentforge/PROJECT_GUARDRAILS.md" ]]; then echo 'Refusing non-regular guardrail policy' >&2; exit 1; fi
policy_tmp="$(mktemp "$TARGET/.agentforge/.project-guardrails.XXXXXX")"
cp "$ROOT/internal/guardrails/PROJECT_GUARDRAILS.md" "$policy_tmp"
chmod 644 "$policy_tmp"
mv "$policy_tmp" "$TARGET/.agentforge/PROJECT_GUARDRAILS.md"
for instructions in AGENTS.md .agentforge/AGENTS.md CLAUDE.md GEMINI.md .cursor/rules/agentforge.mdc .opencode/AGENTS.md .opencode/skills/agentforge-guardrails/SKILL.md; do
 ensure_managed_instructions "$TARGET/$instructions"
done
if ! git -C "$TARGET" rev-parse --is-inside-work-tree >/dev/null 2>&1; then git init "$TARGET"; fi
echo 'Guardrails installed. Review existing instructions and reconcile state before work. No consumer commit created.'

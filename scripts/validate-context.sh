#!/usr/bin/env bash
set -euo pipefail
p="${1:-.}"; failed=0
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
for d in .agentforge .project .agents .agents/skills .claude .claude/skills .cursor .cursor/rules .cursor/skills .gemini .gemini/skills .opencode .opencode/skills docs; do
 if [[ -L "$p/$d" ]]; then echo "UNSAFE SYMLINK DIRECTORY $d"; failed=1; fi
done
for f in AGENTS.md .agentforge/AGENTS.md .project/CONTEXT.md .project/STATE.md .project/TASKS.md .project/HANDOFF.md .project/SECURITY_REGISTER.md docs/IDEA.md docs/PRD.md docs/AGENT_PLAN.md; do
 if [[ -L "$p/$f" || ! -s "$p/$f" ]]; then echo "MISSING OR UNSAFE $f"; failed=1; fi
done
for f in .agents/skills/agent-planner/SKILL.md .claude/skills/agent-planner/SKILL.md .cursor/skills/agent-planner/SKILL.md .gemini/skills/agent-planner/SKILL.md .opencode/skills/agent-planner/SKILL.md; do
 if [[ -L "$p/$f" || ! -s "$p/$f" ]]; then echo "MISSING OR UNSAFE REQUIRED SKILL $f"; failed=1; fi
done
baseline="$ROOT/internal/guardrails/PROJECT_GUARDRAILS.md"
block="$ROOT/internal/guardrails/INSTRUCTION_BLOCK.md"
if [[ -L "$p/.agentforge/PROJECT_GUARDRAILS.md" || ! -f "$p/.agentforge/PROJECT_GUARDRAILS.md" ]] || ! cmp -s "$baseline" "$p/.agentforge/PROJECT_GUARDRAILS.md"; then
 echo 'INVALID .agentforge/PROJECT_GUARDRAILS.md (missing or modified; run agentforge init to restore)'; failed=1
fi
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
for f in AGENTS.md .agentforge/AGENTS.md CLAUDE.md GEMINI.md .cursor/rules/agentforge.mdc; do
 path="$p/$f"
 if [[ -L "$path" || ! -f "$path" ]]; then echo "MISSING OR UNSAFE $f"; failed=1; continue; fi
 if ! awk -v start='<!-- agentforge:managed-instructions:start -->' -v end='<!-- agentforge:managed-instructions:end -->' '
  $0 == start { if (inside) bad=1; inside=1 }
  inside { print }
  $0 == end { if (!inside) bad=1; inside=0 }
  END { if (inside || bad) exit 2 }
 ' "$path" > "$tmp/block" || ! cmp -s "$block" "$tmp/block"; then
  echo "INVALID managed guardrail block in $f"; failed=1
 fi
done
git -C "$p" status --short || failed=1
if [[ "$failed" == 0 ]]; then echo 'Managed guardrails valid; inspect actual tests and state separately.'; fi
exit "$failed"

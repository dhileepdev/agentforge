#!/usr/bin/env bash
set -euo pipefail
p="${1:-.}"; failed=0
for f in AGENTS.md .agentforge/AGENTS.md .project/CONTEXT.md .project/STATE.md .project/TASKS.md .project/HANDOFF.md; do
 if [[ ! -s "$p/$f" ]]; then echo "MISSING $f"; failed=1; fi
done
git -C "$p" status --short || failed=1
echo 'Structural validation only; inspect actual tests and state separately.'
exit "$failed"

#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"
mkdir -p "$HOME/.local/bin"
(cd "$root" && go build -o "$HOME/.local/bin/agentforge" ./cmd/agentforge)
"$HOME/.local/bin/agentforge" version
printf 'Set in your shell configuration (remove old agentforge function/alias first):\nexport AGENTFORGE_HOME=%q\nexport PATH="$HOME/.local/bin:$PATH"\n' "$root"
for f in "$HOME/.zshrc" "$HOME/.zprofile" "$HOME/.bashrc"; do if [[ -f "$f" ]]; then grep -nE 'agentforge[[:space:]]*\(|alias[[:space:]]+agentforge=' "$f" || true; fi; done

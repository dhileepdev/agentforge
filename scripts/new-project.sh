#!/usr/bin/env bash
set -euo pipefail
[[ $# -eq 2 ]] || { echo 'Usage: new-project.sh DIRECTORY BLUEPRINT' >&2; exit 2; }
[[ ! -e "$1" ]] || { echo 'Target exists; use bootstrap.sh for adoption' >&2; exit 1; }
exec "$(dirname "$0")/bootstrap.sh" "$1" "$2"

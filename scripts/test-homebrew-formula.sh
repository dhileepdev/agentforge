#!/usr/bin/env bash
set -euo pipefail
if [[ $# != 2 || ! -f "$2" ]]; then
  echo 'Usage: test-homebrew-formula.sh VERSION CHECKSUMS_FILE' >&2
  exit 2
fi
root="$(cd "$(dirname "$0")/.." && pwd)"
version="$1"
checksums="$2"
tmp="$(mktemp -d "${TMPDIR:-/tmp}/agentforge-formula-test.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT
formula="$tmp/agentforge.rb"
bash "$root/scripts/update-homebrew-formula.sh" "$version" "$checksums" "$formula"
for platform in darwin_arm64 darwin_amd64 linux_arm64 linux_amd64; do
  archive="agentforge_${version}_${platform}.tar.gz"
  expected="$(awk -v name="$archive" '$2 == name || $2 == "*" name { print $1 }' "$checksums")"
  [[ "$expected" =~ ^[[:xdigit:]]{64}$ ]]
  if ! grep -Fq "$expected" "$formula" || ! grep -Fq "_${platform}.tar.gz" "$formula"; then
    echo "Generated formula is missing $platform URL or checksum." >&2
    exit 1
  fi
done
for resource in 'bin.install "agentforge"' '(share/"agentforge").install' 'scripts/bootstrap.sh'; do
  if ! grep -Fq "$resource" "$formula"; then
    echo "Generated formula is missing install behavior: $resource" >&2
    exit 1
  fi
done
echo "PASS: generated Homebrew formula covers all four binary targets and toolkit resources for $version."

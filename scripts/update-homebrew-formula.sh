#!/usr/bin/env bash
set -euo pipefail
if [[ $# != 3 ]]; then
  echo 'Usage: update-homebrew-formula.sh VERSION CHECKSUMS_FILE OUTPUT_FORMULA' >&2
  exit 2
fi
version="$1"
checksums="$2"
output="$3"
if [[ ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ || ! -f "$checksums" ]]; then
  echo 'Invalid version or missing checksum manifest.' >&2
  exit 2
fi

checksum_for() {
  local archive="$1" value
  value="$(awk -v name="$archive" '$2 == name || $2 == "*" name { print $1 }' "$checksums")"
  if [[ ! "$value" =~ ^[[:xdigit:]]{64}$ ]]; then
    echo "Missing or ambiguous SHA-256 checksum for $archive." >&2
    return 1
  fi
  printf '%s' "$value"
}

mac_arm="$(checksum_for "agentforge_${version}_darwin_arm64.tar.gz")"
mac_intel="$(checksum_for "agentforge_${version}_darwin_amd64.tar.gz")"
linux_arm="$(checksum_for "agentforge_${version}_linux_arm64.tar.gz")"
linux_intel="$(checksum_for "agentforge_${version}_linux_amd64.tar.gz")"
mkdir -p "$(dirname "$output")"
tmp="$(mktemp "$(dirname "$output")/.agentforge-formula.XXXXXX")"
trap 'rm -f "$tmp"' EXIT
cat > "$tmp" <<FORMULA
class Agentforge < Formula
  desc "Guardrail-first toolkit for AI-assisted software projects"
  homepage "https://github.com/dhileepdev/agentforge"
  version "$version"

  on_macos do
    on_arm do
      url "https://github.com/dhileepdev/agentforge/releases/download/v#{version}/agentforge_#{version}_darwin_arm64.tar.gz"
      sha256 "$mac_arm"
    end
    on_intel do
      url "https://github.com/dhileepdev/agentforge/releases/download/v#{version}/agentforge_#{version}_darwin_amd64.tar.gz"
      sha256 "$mac_intel"
    end
  end

  on_linux do
    on_arm do
      url "https://github.com/dhileepdev/agentforge/releases/download/v#{version}/agentforge_#{version}_linux_arm64.tar.gz"
      sha256 "$linux_arm"
    end
    on_intel do
      url "https://github.com/dhileepdev/agentforge/releases/download/v#{version}/agentforge_#{version}_linux_amd64.tar.gz"
      sha256 "$linux_intel"
    end
  end

  def install
    bin.install "agentforge"
    (share/"agentforge").install "AGENTS.md", "adapters", "internal", "prompts", "scripts", "skills", "standards", "templates"
  end

  test do
    assert_equal version.to_s, shell_output("#{bin}/agentforge version").strip
    assert_predicate share/"agentforge/scripts/bootstrap.sh", :exist?
  end
end
FORMULA
mv "$tmp" "$output"

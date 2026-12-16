#!/usr/bin/env bash
set -euo pipefail

repository="https://github.com/dhileepdev/agentforge"
version="latest"
usage() {
  echo 'Usage: install-release.sh [--version VERSION|latest]' >&2
}
while (($#)); do
  case "$1" in
    --version)
      (($# >= 2)) || { usage; exit 2; }
      version="$2"
      shift 2
      ;;
    --help|-h)
      usage
      exit 0
      ;;
    *)
      usage
      exit 2
      ;;
  esac
done

if [[ "$version" != latest && ! "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]]; then
  echo 'Version must be latest or a semantic version such as 0.5.2.' >&2
  exit 2
fi
for command in curl tar awk uname mktemp chmod mv cp grep mkdir tr; do
  command -v "$command" >/dev/null 2>&1 || { echo "Required command not found: $command" >&2; exit 1; }
done

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m)"
case "$arch" in
  x86_64) arch=amd64 ;;
  aarch64|arm64) arch=arm64 ;;
  *) echo "Unsupported architecture: $arch" >&2; exit 1 ;;
esac
case "$os/$arch" in
  darwin/amd64|darwin/arm64|linux/amd64|linux/arm64) ;;
  *) echo "Unsupported platform: $os/$arch" >&2; exit 1 ;;
esac

if command -v sha256sum >/dev/null 2>&1; then
  checksum_tool=sha256sum
elif command -v shasum >/dev/null 2>&1; then
  checksum_tool=shasum
else
  echo 'Required command not found: sha256sum or shasum' >&2
  exit 1
fi

tmp="$(mktemp -d "${TMPDIR:-/tmp}/agentforge-release.XXXXXX")"
trap 'rm -rf "$tmp"' EXIT
release_url="$repository/releases"
if [[ "$version" == latest ]]; then
  effective_url="$(curl -fLsS --retry 3 --connect-timeout 10 --max-time 120 -o /dev/null -w '%{url_effective}' "$release_url/latest")"
  tag="${effective_url##*/}"
  if [[ ! "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]]; then
    echo 'Could not determine the latest stable AgentForge release tag.' >&2
    exit 1
  fi
  version="${tag#v}"
else
  tag="v$version"
fi

archive="agentforge_${version}_${os}_${arch}.tar.gz"
checksums="$tmp/checksums.txt"
archive_path="$tmp/$archive"
curl -fLsS --retry 3 --connect-timeout 10 --max-time 120 -o "$checksums" "$release_url/download/$tag/checksums.txt"
curl -fLsS --retry 3 --connect-timeout 10 --max-time 120 -o "$archive_path" "$release_url/download/$tag/$archive"

expected="$(awk -v name="$archive" '$2 == name || $2 == "*" name { print $1 }' "$checksums")"
if [[ ! "$expected" =~ ^[[:xdigit:]]{64}$ ]]; then
  echo "No unique SHA-256 checksum found for $archive." >&2
  exit 1
fi
if [[ "$checksum_tool" == sha256sum ]]; then
  printf '%s  %s\n' "$expected" "$archive_path" | sha256sum -c - >/dev/null
else
  printf '%s  %s\n' "$expected" "$archive_path" | shasum -a 256 -c - >/dev/null
fi

listing="$tmp/archive.list"
tar -tzf "$archive_path" > "$listing"
while IFS= read -r entry; do
  safe_entry="${entry%/}"
  case "/$safe_entry/" in
    *'/../'*|*'//'*|/*/../*) echo "Unsafe path in release archive: $entry" >&2; exit 1 ;;
  esac
done < "$listing"
if ! awk '$0 == "agentforge" { found=1 } END { exit !found }' "$listing"; then
  echo 'Release archive does not contain the agentforge executable.' >&2
  exit 1
fi
stage="$tmp/stage"
mkdir "$stage"
tar -xzf "$archive_path" -C "$stage"
chmod 755 "$stage/agentforge"
actual_version="$("$stage/agentforge" version)"
if [[ "$actual_version" != "$version" ]]; then
  echo "Release version mismatch: archive says $version, executable reports $actual_version." >&2
  exit 1
fi

bin_dir="$HOME/.local/bin"
versions_dir="$HOME/.local/share/agentforge/versions"
install_dir="$versions_dir/$tag"
launcher="$bin_dir/agentforge"
mkdir -p "$bin_dir" "$versions_dir"
if [[ -L "$launcher" || ( -e "$launcher" && ! -f "$launcher" ) ]]; then
  echo "Refusing to replace non-regular launcher path: $launcher" >&2
  exit 1
fi
if [[ -f "$launcher" ]] && ! grep -Fq '# agentforge managed launcher' "$launcher"; then
  echo "Refusing to replace an existing user file: $launcher" >&2
  exit 1
fi
if [[ -e "$install_dir" || -L "$install_dir" ]]; then
  if [[ -L "$install_dir" || ! -d "$install_dir" || ! -f "$install_dir/agentforge" || ! -f "$install_dir/scripts/bootstrap.sh" || ! -f "$install_dir/scripts/sync-skills.sh" || ! -f "$install_dir/internal/guardrails/PROJECT_GUARDRAILS.md" ]] || [[ "$("$install_dir/agentforge" version 2>/dev/null || true)" != "$version" ]]; then
    echo "Refusing to replace existing release directory: $install_dir" >&2
    exit 1
  fi
else
  stage_dir="$(mktemp -d "$versions_dir/.agentforge-$tag.XXXXXX")"
  cp -R "$stage/." "$stage_dir/"
  chmod 755 "$stage_dir/agentforge"
  mv "$stage_dir" "$install_dir"
fi

launcher_tmp="$(mktemp "$bin_dir/.agentforge-launcher.XXXXXX")"
cat > "$launcher_tmp" <<EOF
#!/bin/sh
# agentforge managed launcher
AGENTFORGE_VERSION='$tag'
export AGENTFORGE_HOME="\${AGENTFORGE_HOME:-\$HOME/.local/share/agentforge/versions/\$AGENTFORGE_VERSION}"
exec "\$HOME/.local/share/agentforge/versions/\$AGENTFORGE_VERSION/agentforge" "\$@"
EOF
chmod 755 "$launcher_tmp"
mv -f "$launcher_tmp" "$launcher"
echo "Installed AgentForge $version for $os/$arch to $launcher"
echo 'Ensure ~/.local/bin is on PATH.'

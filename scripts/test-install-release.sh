#!/usr/bin/env bash
set -euo pipefail
trap 'status=$?; printf "FAIL: %s:%s: %s (exit %s)\\n" "${BASH_SOURCE[0]}" "$LINENO" "$BASH_COMMAND" "$status" >&2; exit "$status"' ERR
root="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
mockbin="$tmp/mockbin"
fixture="$tmp/fixture"
mkdir -p "$mockbin" "$fixture/package/scripts" "$fixture/package/internal/guardrails"
cat > "$fixture/package/agentforge" <<'BIN'
#!/usr/bin/env bash
[[ "${1:-}" == version ]] || exit 2
printf '%s\n' "$FIXTURE_BINARY_VERSION"
BIN
chmod 755 "$fixture/package/agentforge"
printf '#!/usr/bin/env bash\n' > "$fixture/package/scripts/bootstrap.sh"
printf '#!/usr/bin/env bash\n' > "$fixture/package/scripts/sync-skills.sh"
printf 'guardrails\n' > "$fixture/package/internal/guardrails/PROJECT_GUARDRAILS.md"

os="$(uname -s | tr '[:upper:]' '[:lower:]')"
arch="$(uname -m)"
case "$arch" in x86_64) arch=amd64 ;; aarch64|arm64) arch=arm64 ;; esac
asset="agentforge_0.5.2_${os}_${arch}.tar.gz"
(cd "$fixture/package" && tar -czf "$fixture/$asset" agentforge scripts internal)
(cd "$fixture" && shasum -a 256 "$asset" > checksums.txt)
cp "$fixture/$asset" "$fixture/agentforge_0.5.3_${os}_${arch}.tar.gz"
export FIXTURE_DIR="$fixture" FIXTURE_TAG=v0.5.2 FIXTURE_BINARY_VERSION=0.5.2
cat > "$mockbin/curl" <<'CURL'
#!/usr/bin/env bash
set -euo pipefail
output=""
write_out=""
url=""
while (($#)); do
  case "$1" in
    -o) output="$2"; shift 2 ;;
    -w) write_out="$2"; shift 2 ;;
    -*) shift ;;
    *) url="$1"; shift ;;
  esac
done
effective="https://github.com/dhileepdev/agentforge/releases/tag/$FIXTURE_TAG"
case "$url" in
  */releases/latest) ;;
  */checksums.txt) source_file="$FIXTURE_DIR/checksums.txt" ;;
  */"$FIXTURE_TAG"/*.tar.gz) source_file="$FIXTURE_DIR/${url##*/}" ;;
  *) echo "unexpected URL: $url" >&2; exit 22 ;;
esac
if [[ -n "${source_file:-}" ]]; then
  [[ -f "$source_file" ]] || exit 22
  cat "$source_file" > "$output"
fi
if [[ "$write_out" == '%{url_effective}' ]]; then printf '%s' "$effective"; fi
CURL
chmod 755 "$mockbin/curl"
export PATH="$mockbin:$PATH"

home="$tmp/home"
HOME="$home" bash "$root/scripts/install-release.sh" --version latest >/dev/null
actual="$(env -u AGENTFORGE_HOME HOME="$home" "$home/.local/bin/agentforge" version)"
if [[ "$actual" != 0.5.2 ]]; then
  printf 'FAIL: installed launcher reported version <%s>, want <0.5.2>\\n' "$actual" >&2
  exit 1
fi
[[ -s "$home/.local/share/agentforge/versions/v0.5.2/internal/guardrails/PROJECT_GUARDRAILS.md" ]]

export FIXTURE_TAG=v0.5.3
if HOME="$home" bash "$root/scripts/install-release.sh" --version latest >/dev/null 2>&1; then
  echo 'installer accepted an archive missing a matching checksum' >&2
  exit 1
fi
actual="$(env -u AGENTFORGE_HOME HOME="$home" "$home/.local/bin/agentforge" version)"
if [[ "$actual" != 0.5.2 ]]; then
  printf 'FAIL: rejected update changed installed launcher version to <%s>, want <0.5.2>\\n' "$actual" >&2
  exit 1
fi

user_home="$tmp/user-home"
mkdir -p "$user_home/.local/bin"
printf 'user data\n' > "$user_home/.local/bin/agentforge"
if HOME="$user_home" bash "$root/scripts/install-release.sh" --version 0.5.2 >/dev/null 2>&1; then
  echo 'installer replaced a user-owned launcher' >&2
  exit 1
fi
[[ "$(cat "$user_home/.local/bin/agentforge")" == 'user data' ]]
echo 'PASS: release installer verifies checksums, installs toolkit resources, preserves existing releases, and refuses user-owned launchers.'

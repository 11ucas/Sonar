#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

REPO="$TMP/repo"
BIN="$TMP/bin"
mkdir -p "$REPO/packaging/macos/zh-Hans.lproj" "$REPO/packaging/macos/fskit" "$BIN"
cp "$ROOT/packaging/go-build-flags.env" "$REPO/packaging/"
cp "$ROOT/packaging/macos/build-app.sh" "$ROOT/packaging/macos/build-fskit.sh" "$ROOT/packaging/macos/hdiutil.sh" "$REPO/packaging/macos/"
cp "$ROOT/packaging/macos/fskit/"* "$REPO/packaging/macos/fskit/"
cp "$ROOT/packaging/macos/Info.plist.tmpl" "$REPO/packaging/macos/"
cp "$ROOT/packaging/macos/com.11ucas.sonar.daemon.plist" "$REPO/packaging/macos/"
cp "$ROOT/packaging/macos/zh-Hans.lproj/InfoPlist.strings" "$REPO/packaging/macos/zh-Hans.lproj/"
chmod +x "$REPO/packaging/macos/build-app.sh"

cat > "$BIN/uname" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "-s" ]]; then
  echo Darwin
  exit 0
fi
/usr/bin/uname "$@"
STUB

cat > "$BIN/go" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
out=""
args=("$@")
i=0
while [[ "$i" -lt "${#args[@]}" ]]; do
  if [[ "${args[$i]}" == "-o" ]]; then
    out="${args[$((i + 1))]:-}"
  fi
  i=$((i + 1))
done
[[ -n "$out" ]] || { echo "fake go: missing -o" >&2; exit 1; }
mkdir -p "$(dirname "$out")"
printf '#!/bin/sh\nexit 0\n' > "$out"
chmod +x "$out"
STUB

cat > "$BIN/security" <<'STUB'
#!/usr/bin/env bash
exit 0
STUB

cat > "$BIN/xcrun" <<'STUB'
#!/usr/bin/env bash
exit 1
STUB

cat > "$BIN/xattr" <<'STUB'
#!/usr/bin/env bash
exit 0
STUB

cat > "$BIN/codesign" <<'STUB'
#!/usr/bin/env bash
exit 0
STUB

cat > "$BIN/ditto" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'ditto %s\n' "$*" >> "${PACKAGE_CALLS:?}"
if [[ "${1:-}" == "-c" ]]; then
  dest="${!#}"
  mkdir -p "$(dirname "$dest")"
  : > "$dest"
  exit 0
fi
src="${1:-}" dest="${2:-}"
mkdir -p "$dest"
cp -R "$src/." "$dest/"
STUB

cat > "$BIN/hdiutil" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "${HDIUTIL_CALLS:?}"
if [[ "${1:-}" == "verify" ]]; then
  remaining="$(cat "${HDIUTIL_FAIL_COUNT:?}" 2>/dev/null || echo 0)"
  if [[ "$remaining" -gt 0 ]]; then
    echo $((remaining - 1)) > "$HDIUTIL_FAIL_COUNT"
    echo "hdiutil: verify failed - Resource temporarily unavailable" >&2
    exit 1
  fi
fi
if [[ "${1:-}" == "create" ]]; then
  dest="${!#}"
  mkdir -p "$(dirname "$dest")"
  : > "$dest"
fi
exit 0
STUB

chmod +x "$BIN/uname" "$BIN/go" "$BIN/security" "$BIN/xcrun" "$BIN/xattr" "$BIN/codesign" "$BIN/ditto" "$BIN/hdiutil"

export PATH="$BIN:$PATH"
export PACKAGE_CALLS="$TMP/package-calls.log"
export HDIUTIL_CALLS="$TMP/hdiutil-calls.log"
export HDIUTIL_FAIL_COUNT="$TMP/hdiutil-fail-count"
export SONAR_ALLOW_ADHOC=1
export SONAR_HDIUTIL_RETRY_DELAY=0
cd "$REPO"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

: > "$HDIUTIL_CALLS"
SONAR_APP_ONLY=1 "$REPO/packaging/macos/build-app.sh" arm64 0.0.0-test > "$TMP/app-only.log" 2>&1 || {
  cat "$TMP/app-only.log" >&2
  fail "SONAR_APP_ONLY=1 build failed"
}
APP="$REPO/dist/macos-arm64/Sonar.app"
[[ -x "$APP/Contents/MacOS/sonar" ]] || fail "expected Sonar.app executable"
[[ ! -e "$REPO/dist/Sonar-0.0.0-test-darwin-arm64.zip" ]] || fail "SONAR_APP_ONLY=1 must skip zip"
[[ ! -e "$REPO/dist/Sonar-0.0.0-test-darwin-arm64.dmg" ]] || fail "SONAR_APP_ONLY=1 must skip dmg"
[[ ! -s "$HDIUTIL_CALLS" ]] || fail "SONAR_APP_ONLY=1 must not call hdiutil"

rm -rf "$REPO/dist"
: > "$HDIUTIL_CALLS"
echo 2 > "$HDIUTIL_FAIL_COUNT"
"$REPO/packaging/macos/build-app.sh" arm64 0.0.0-test > "$TMP/full.log" 2>&1 || {
  cat "$TMP/full.log" >&2
  fail "full macOS package build failed"
}
[[ -f "$REPO/dist/Sonar-0.0.0-test-darwin-arm64.zip" ]] || fail "expected zip artifact"
[[ -f "$REPO/dist/Sonar-0.0.0-test-darwin-arm64.dmg" ]] || fail "expected dmg artifact"
grep -q '^create ' "$HDIUTIL_CALLS" || fail "expected hdiutil create"
[[ "$(grep -c '^verify ' "$HDIUTIL_CALLS")" == "3" ]] || fail "expected hdiutil verify to retry twice, got: $(cat "$HDIUTIL_CALLS")"

echo "packaging/macos/build-app_test.sh: all checks passed"

#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

REPO="$TMP/repo"
BIN="$TMP/bin"
mkdir -p "$REPO/packaging/macos" "$BIN"
cp "$ROOT/packaging/macos/run-e2e.sh" "$ROOT/packaging/macos/hdiutil.sh" "$REPO/packaging/macos/"
chmod +x "$REPO/packaging/macos/run-e2e.sh"

cat > "$REPO/packaging/macos/build-app.sh" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "${SONAR_APP_ONLY:-}" > "${BUILD_APP_ENV_LOG:?}"
mkdir -p "$PWD/dist/macos-arm64/Sonar.app/Contents/MacOS"
printf '#!/bin/sh\nexit 0\n' > "$PWD/dist/macos-arm64/Sonar.app/Contents/MacOS/sonar"
chmod +x "$PWD/dist/macos-arm64/Sonar.app/Contents/MacOS/sonar"
STUB
chmod +x "$REPO/packaging/macos/build-app.sh"

cat > "$BIN/hdiutil" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "${HDIUTIL_CALLS:?}"
cmd="${1:-}"
if [[ "$cmd" == "create" || "$cmd" == "attach" ]]; then
  count_file="${HDIUTIL_FAIL_PREFIX:?}.${cmd}"
  remaining="$(cat "$count_file" 2>/dev/null || echo 0)"
  if [[ "$remaining" -gt 0 ]]; then
    echo $((remaining - 1)) > "$count_file"
    echo "hdiutil: $cmd failed - Resource temporarily unavailable" >&2
    exit 1
  fi
fi
if [[ "$cmd" == "create" ]]; then
  : > "${!#}"
fi
if [[ "$cmd" == "attach" ]]; then
  echo "/dev/disk9 Apple_APFS"
fi
exit 0
STUB

cat > "$BIN/go" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'go %s\n' "$*" >> "${GO_CALLS:?}"
exit 0
STUB

cat > "$BIN/sudo" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'sudo %s\n' "$*" >> "${GO_CALLS:?}"
exit 0
STUB

chmod +x "$BIN/hdiutil" "$BIN/go" "$BIN/sudo"

export PATH="$BIN:$PATH"
export BUILD_APP_ENV_LOG="$TMP/build-app-env.log"
export HDIUTIL_CALLS="$TMP/hdiutil-calls.log"
export HDIUTIL_FAIL_PREFIX="$TMP/hdiutil-fail"
export GO_CALLS="$TMP/go-calls.log"
export SONAR_HDIUTIL_RETRY_DELAY=0
echo 1 > "${HDIUTIL_FAIL_PREFIX}.create"
echo 1 > "${HDIUTIL_FAIL_PREFIX}.attach"

cd "$REPO"
./packaging/macos/run-e2e.sh > "$TMP/out" 2>&1 || {
  cat "$TMP/out" >&2
  echo "FAIL: run-e2e.sh failed" >&2
  exit 1
}

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

[[ "$(cat "$BUILD_APP_ENV_LOG")" == "1" ]] || fail "run-e2e.sh must set SONAR_APP_ONLY=1"
[[ "$(grep -c '^create ' "$HDIUTIL_CALLS")" == "2" ]] || fail "expected hdiutil create retry"
[[ "$(grep -c '^attach ' "$HDIUTIL_CALLS")" == "2" ]] || fail "expected hdiutil attach retry"
grep -q '^detach ' "$HDIUTIL_CALLS" || fail "expected hdiutil detach cleanup"
grep -q -- '-tags=e2e' "$GO_CALLS" || fail "expected core E2E suite"
grep -q -- '-run \^TestNativeSystemSearch\$' "$GO_CALLS" || fail "expected Spotlight verification"

echo "packaging/macos/run-e2e_test.sh: all checks passed"

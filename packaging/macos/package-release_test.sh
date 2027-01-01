#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

REPO="$TMP/repo"
mkdir -p "$REPO/packaging/macos" "$REPO/dist"
cp "$ROOT/packaging/macos/package-release.sh" "$REPO/packaging/macos/package-release.sh"
cp "$ROOT/packaging/macos/hdiutil.sh" "$REPO/packaging/macos/hdiutil.sh"
chmod +x "$REPO/packaging/macos/package-release.sh"
printf 'stale\n' > "$REPO/dist/stale.txt"

cat > "$REPO/packaging/macos/build-app.sh" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
arch="$1"
version="$2"
ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
# shellcheck source=packaging/macos/hdiutil.sh
source "${ROOT_DIR}/packaging/macos/hdiutil.sh"

printf 'start %s %s lock=%s\n' "$arch" "$version" "${SONAR_HDIUTIL_LOCK_FILE:-}" >> "${EVENT_LOG:?}"
[[ -n "${SONAR_HDIUTIL_LOCK_FILE:-}" ]] || { echo "missing SONAR_HDIUTIL_LOCK_FILE" >&2; exit 1; }

critical_section() {
  local active="${ACTIVE_FILE:?}"
  if [[ -f "$active" ]]; then
    echo "OVERLAP DETECTED in hdiutil lock for $arch" >&2
    exit 9
  fi
  printf '%s\n' "$arch" > "$active"
  sleep 0.2
  rm -f "$active"
}

hdiutil_with_lock critical_section

if [[ "${FAIL_ARCH:-}" == "$arch" ]]; then
  echo "simulated failure for $arch" >&2
  exit 1
fi
mkdir -p "${ROOT_DIR}/dist"
printf 'artifact-%s-%s\n' "$arch" "$version" > "${ROOT_DIR}/dist/Sonar-${version}-darwin-${arch}.dmg"
echo "done ${arch} ${version}"
STUB
chmod +x "$REPO/packaging/macos/build-app.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# 1. Parallel arm64 + amd64 build succeeds, cleans stale dist, and serializes hdiutil lock.
: > "$TMP/events.log"
rm -f "$TMP/active"
(
  export EVENT_LOG="$TMP/events.log"
  export ACTIVE_FILE="$TMP/active"
  export SONAR_HDIUTIL_LOCK_POLL_DELAY=0.05
  "$REPO/packaging/macos/package-release.sh" "1.0.1"
) > "$TMP/out" 2>&1 || {
  cat "$TMP/out" >&2
  fail "package-release.sh should succeed for arm64 + amd64"
}
[[ ! -f "$REPO/dist/stale.txt" ]] || fail "expected stale dist files to be removed"
[[ -f "$REPO/dist/Sonar-1.0.1-darwin-arm64.dmg" ]] || fail "missing arm64 artifact"
[[ -f "$REPO/dist/Sonar-1.0.1-darwin-amd64.dmg" ]] || fail "missing amd64 artifact"
grep -q '=== \[darwin/arm64\] build output (exit=0) ===' "$TMP/out" || fail "missing arm64 output header"
grep -q '=== \[darwin/amd64\] build output (exit=0) ===' "$TMP/out" || fail "missing amd64 output header"

# 2. Failure in one architecture fails the wrapper while still printing both logs.
: > "$TMP/events.log"
rm -f "$TMP/active"
if (
  export EVENT_LOG="$TMP/events.log"
  export ACTIVE_FILE="$TMP/active"
  export SONAR_HDIUTIL_LOCK_POLL_DELAY=0.05
  export FAIL_ARCH="amd64"
  "$REPO/packaging/macos/package-release.sh" "1.0.1"
) > "$TMP/fail-out" 2>&1; then
  fail "package-release.sh must fail when any arch fails"
fi
grep -q '=== \[darwin/arm64\] build output (exit=0) ===' "$TMP/fail-out" || {
  cat "$TMP/fail-out" >&2
  fail "expected arm64 log even when amd64 fails"
}
grep -q '=== \[darwin/amd64\] build output (exit=1) ===' "$TMP/fail-out" || {
  cat "$TMP/fail-out" >&2
  fail "expected amd64 failure status"
}
grep -q 'simulated failure for amd64' "$TMP/fail-out" || {
  cat "$TMP/fail-out" >&2
  fail "expected amd64 failure details"
}

echo "packaging/macos/package-release_test.sh: all checks passed"

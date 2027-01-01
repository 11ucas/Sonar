#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

REPO="$TMP/repo"
BIN="$TMP/bin"
mkdir -p "$REPO/packaging" "$REPO/ios" "$BIN"
cp "$ROOT/packaging/ios-run-tests.sh" "$REPO/packaging/ios-run-tests.sh"
chmod +x "$REPO/packaging/ios-run-tests.sh"
printf '0.4.12\n' > "$REPO/VERSION"

cat > "$REPO/ios/package-ios_test.sh" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'package-ios_test\n' >> "${CALL_LOG:?}"
STUB

cat > "$REPO/ios/build-core_test.sh" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'build-core_test\n' >> "${CALL_LOG:?}"
STUB

cat > "$REPO/ios/build-core.sh" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'build-core\n' >> "${XCODE_LOG:?}"
printf 'target=%s output=%s\n' "${SONAR_IOS_GOMOBILE_TARGET:-}" "${1:-}" > "${BUILD_CORE_LOG:?}"
mkdir -p "${1:?}"
STUB

chmod +x "$REPO/ios/package-ios_test.sh" "$REPO/ios/build-core_test.sh" "$REPO/ios/build-core.sh"

cat > "$BIN/uname" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "-m" ]]; then
  printf '%s\n' "${FAKE_UNAME_M:?}"
  exit 0
fi
/usr/bin/uname "$@"
STUB

cat > "$BIN/xcodebuild" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'xcodebuild %s\n' "$*" >> "${XCODE_LOG:?}"
if [[ "${1:-}" == "-version" ]]; then
  printf 'Xcode 16.0\n'
fi
exit 0
STUB

cat > "$BIN/xcrun" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'xcrun %s\n' "$*" >> "${XCODE_LOG:?}"
if [[ "${1:-}" == "simctl" && "${2:-}" == "list" ]]; then
  if [[ "${3:-}" == "devices" && "${4:-}" == "available" && "${5:-}" == "-j" ]]; then
    printf '%s\n' '{"devices":{"com.apple.CoreSimulator.SimRuntime.iOS-18-0":[{"udid":"SIM-123","isAvailable":true,"name":"iPhone 16"}]}}'
  else
    printf 'iPhone 16 (SIM-123) (Shutdown)\n'
  fi
fi
exit 0
STUB

chmod +x "$BIN/uname" "$BIN/xcodebuild" "$BIN/xcrun"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

run_case() {
  local arch="$1" expected_target="$2"
  : > "$TMP/calls.log"
  : > "$TMP/build-core.log"
  : > "$TMP/xcode.log"
  (
    export PATH="$BIN:$PATH"
    export FAKE_UNAME_M="$arch"
    export CALL_LOG="$TMP/calls.log"
    export BUILD_CORE_LOG="$TMP/build-core.log"
    export XCODE_LOG="$TMP/xcode.log"
    cd "$REPO"
    ./packaging/ios-run-tests.sh > "$TMP/out" 2>&1
  ) || {
    cat "$TMP/out" >&2
    fail "ios-run-tests.sh failed for $arch"
  }
  [[ "$(cat "$TMP/build-core.log")" == "target=$expected_target output=$REPO/ios/build/SonarCore.xcframework" ]] || \
    fail "unexpected build-core invocation for $arch: $(cat "$TMP/build-core.log")"
  grep -q '^build-core_test$' "$TMP/calls.log" || fail "expected build-core_test.sh to run"
  grep -q '^package-ios_test$' "$TMP/calls.log" || fail "expected package-ios_test.sh to run"
  grep -q '^xcodebuild test ' "$TMP/xcode.log" || fail "expected xcodebuild test to run"
}

run_case arm64 iossimulator/arm64
run_case x86_64 iossimulator/amd64

# Normal run boots the simulator before running build-core.sh.
boot_line="$(grep -n '^xcrun simctl boot SIM-123$' "$TMP/xcode.log" | head -n 1 | cut -d: -f1)"
build_line="$(grep -n '^build-core$' "$TMP/xcode.log" | head -n 1 | cut -d: -f1)"
[[ -n "$boot_line" && -n "$build_line" && "$boot_line" -lt "$build_line" ]] || \
  fail "expected simulator boot before build-core.sh, got: $(cat "$TMP/xcode.log")"

# --preboot selects the simulator, boots it, and exports SONAR_IOS_SIMULATOR_ID.
: > "$TMP/xcode.log"
: > "$TMP/github.env"
(
  export PATH="$BIN:$PATH"
  export XCODE_LOG="$TMP/xcode.log"
  export GITHUB_ENV="$TMP/github.env"
  cd "$REPO"
  ./packaging/ios-run-tests.sh --preboot > "$TMP/preboot.out" 2>&1
) || { cat "$TMP/preboot.out" >&2; fail "--preboot should succeed"; }
grep -q '^xcrun simctl boot SIM-123$' "$TMP/xcode.log" || fail "--preboot should boot simulator"
grep -q '^SONAR_IOS_SIMULATOR_ID=SIM-123$' "$TMP/github.env" || fail "--preboot should export SONAR_IOS_SIMULATOR_ID"

# Reusing SONAR_IOS_SIMULATOR_ID skips simctl list devices -j lookup.
: > "$TMP/calls.log"
: > "$TMP/build-core.log"
: > "$TMP/xcode.log"
(
  export PATH="$BIN:$PATH"
  export FAKE_UNAME_M="arm64"
  export CALL_LOG="$TMP/calls.log"
  export BUILD_CORE_LOG="$TMP/build-core.log"
  export XCODE_LOG="$TMP/xcode.log"
  export SONAR_IOS_SIMULATOR_ID="PREBOOT-999"
  cd "$REPO"
  ./packaging/ios-run-tests.sh > "$TMP/reuse.out" 2>&1
) || { cat "$TMP/reuse.out" >&2; fail "reusing SONAR_IOS_SIMULATOR_ID should succeed"; }
if grep -q 'simctl list devices available -j' "$TMP/xcode.log"; then
  fail "reusing SONAR_IOS_SIMULATOR_ID should skip simulator JSON query"
fi
grep -q 'destination platform=iOS Simulator,id=PREBOOT-999' "$TMP/xcode.log" || \
  fail "expected xcodebuild test to use PREBOOT-999"

echo "packaging/ios-run-tests_test.sh: all checks passed"

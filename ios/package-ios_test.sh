#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

REPO="$TMP/repo"
BIN="$TMP/bin"
LOG="$TMP/calls.log"
OUTPUT="$TMP/output.log"
mkdir -p "$REPO/ios" "$BIN"
cp "$ROOT/ios/package-ios.sh" "$REPO/ios/package-ios.sh"
chmod +x "$REPO/ios/package-ios.sh"
printf '0.4.10\n' > "$REPO/VERSION"

cat > "$REPO/ios/build-core.sh" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'build-core %s\n' "${1:-}" >> "${CALL_LOG:?}"
printf '%s\n' "${SONAR_IOS_GOMOBILE_TARGET:-}" > "${CALL_LOG:?}.target"
mkdir -p "${1:?}"
printf 'built\n' > "${1}/.built"
STUB
chmod +x "$REPO/ios/build-core.sh"

cat > "$BIN/xcodebuild" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'xcodebuild %s\n' "$*" >> "${CALL_LOG:?}"
if [[ "${1:-}" == "archive" ]]; then
  if [[ ! -d "$PWD/ios/build/SonarCore.xcframework" ]]; then
    echo "error: There is no XCFramework found at '$PWD/ios/build/SonarCore.xcframework'." >&2
    exit 65
  fi
  archive_path=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      -archivePath) archive_path="${2:-}"; shift 2 ;;
      *) shift ;;
    esac
  done
  [[ -n "$archive_path" ]] || exit 1
  mkdir -p "$archive_path"
  exit 0
fi
if [[ "${1:-}" == "-exportArchive" ]]; then
  export_path=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      -exportPath) export_path="${2:-}"; shift 2 ;;
      *) shift ;;
    esac
  done
  [[ -n "$export_path" ]] || exit 1
  mkdir -p "$export_path"
  printf 'ipa\n' > "$export_path/Sonar.ipa"
  exit 0
fi
echo "unexpected xcodebuild call: $*" >&2
exit 1
STUB
chmod +x "$BIN/xcodebuild"

cat > "$BIN/xcrun" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'xcrun %s\n' "$*" >> "${CALL_LOG:?}"
[[ "${1:-}" == "altool" && "${2:-}" == "--upload-app" ]] || {
  echo "unexpected xcrun call: $*" >&2
  exit 1
}
ipa=""
p8=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    -f) ipa="${2:-}"; shift 2 ;;
    --p8-file-path) p8="${2:-}"; shift 2 ;;
    *) shift ;;
  esac
done
[[ -f "$ipa" ]] || { echo "missing ipa: $ipa" >&2; exit 1; }
[[ -f "$p8" ]] || { echo "missing API key: $p8" >&2; exit 1; }
if [[ -n "${ALTOOL_FAIL_COUNT_FILE:-}" && -f "${ALTOOL_FAIL_COUNT_FILE}" ]]; then
  rem="$(cat "${ALTOOL_FAIL_COUNT_FILE}")"
  if [[ "$rem" -gt 0 ]]; then
    echo $((rem - 1)) > "${ALTOOL_FAIL_COUNT_FILE}"
    echo "${ALTOOL_ERROR:-Error: HTTP 503 Service Unavailable}" >&2
    exit 1
  fi
fi
STUB
chmod +x "$BIN/xcrun"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

run_package() {
  rm -rf "$TMP/work"
  mkdir -p "$TMP/work/asc"
  printf 'stub-key\n' > "$TMP/work/asc/AuthKey.p8"
  : > "$LOG"
  rm -f "$LOG.target"
  (
    unset SONAR_IOS_SKIP_UPLOAD MARKETING_VERSION BUILD_NUMBER
    export PATH="$BIN:$PATH"
    export CALL_LOG="$LOG"
    export SONAR_IOS_SIGNING_WORK_DIR="$TMP/work"
    export SONAR_IOS_TEAM_ID="TEAM123456"
    export SONAR_IOS_PROFILE_NAME="Sonar App Store Distribution"
    export SONAR_APPSTORE_CONNECT_KEY_ID="KEY1234567"
    export SONAR_APPSTORE_CONNECT_ISSUER_ID="issuer-uuid"
    for assignment in "$@"; do
      export "$assignment"
    done
    "$REPO/ios/package-ios.sh"
  ) > "$OUTPUT" 2>&1
}

assert_log() {
  local pattern="$1" message="$2"
  grep -q -- "$pattern" "$LOG" || fail "$message"
}

# Pre-release versions are normalized and the Go core is built first.
run_package MARKETING_VERSION="0.4.10-rc.36a2e99" BUILD_NUMBER=42

first_call="$(head -n 1 "$LOG")"
[[ "$first_call" == "build-core $REPO/ios/build/SonarCore.xcframework" ]] || \
  fail "expected build-core first, got: $first_call"
[[ "$(cat "$LOG.target")" == "ios/arm64" ]] || \
  fail "expected device-only gomobile target ios/arm64, got: $(cat "$LOG.target" 2>/dev/null || true)"
archive_call="$(grep '^xcodebuild archive ' "$LOG" | head -n 1)"
[[ -n "$archive_call" ]] || fail "xcodebuild archive was not called"
[[ "$archive_call" == *"MARKETING_VERSION=0.4.10 "* ]] || \
  fail "expected numeric MARKETING_VERSION=0.4.10, got: $archive_call"
[[ "$archive_call" != *"MARKETING_VERSION=0.4.10-"* ]] || \
  fail "pre-release suffix leaked into MARKETING_VERSION: $archive_call"
[[ "$archive_call" == *"CURRENT_PROJECT_VERSION=42"* ]] || fail "expected build number 42"
grep -q '<key>io.github.sonarapp.ios</key><string>Sonar App Store Distribution</string>' \
  "$TMP/work/ExportOptions.plist" || fail "ExportOptions.plist profile mismatch"
assert_log '^xcrun altool --upload-app -t ios -f ' "expected altool upload"
assert_log '--api-key KEY1234567 --api-issuer issuer-uuid' "unexpected API key arguments"
assert_log "--p8-file-path $TMP/work/asc/AuthKey.p8" "unexpected API key path"
[[ "$(grep -c '^xcrun altool ' "$LOG")" == "1" ]] || fail "expected one altool upload"

# VERSION fallback and skip-upload mode.
run_package SONAR_IOS_SKIP_UPLOAD=1 BUILD_NUMBER=7
[[ "$(cat "$LOG.target")" == "ios/arm64" ]] || \
  fail "expected device-only gomobile target ios/arm64 on skip-upload run"
archive_call="$(grep '^xcodebuild archive ' "$LOG" | head -n 1)"
[[ "$archive_call" == *"MARKETING_VERSION=0.4.10"* ]] || fail "VERSION fallback failed"
if grep -q '^xcrun ' "$LOG"; then
  fail "SONAR_IOS_SKIP_UPLOAD=1 should skip altool"
fi
grep -q 'Skipped upload' "$OUTPUT" || fail "expected skip upload message"

# Invalid marketing versions fail before building.
if run_package MARKETING_VERSION="0.4"; then
  fail "invalid MARKETING_VERSION should fail"
fi
grep -q 'Invalid MARKETING_VERSION' "$OUTPUT" || fail "expected invalid version error"
if grep -q '^xcodebuild ' "$LOG"; then
  fail "invalid version should fail before xcodebuild"
fi

# Transient altool upload error retries and succeeds.
echo 1 > "$TMP/altool-fail-count"
run_package BUILD_NUMBER=43 SONAR_ALTOOL_RETRY_DELAY=0 SONAR_ALTOOL_MAX_ATTEMPTS=3 \
  ALTOOL_FAIL_COUNT_FILE="$TMP/altool-fail-count" \
  ALTOOL_ERROR="Error: Could not connect to App Store Connect (NSURLErrorDomain timed out)"
[[ "$(grep -c '^xcrun altool ' "$LOG")" == "2" ]] || \
  fail "expected transient altool error to retry once, got: $(grep -c '^xcrun altool ' "$LOG")"

# Non-transient altool validation error fails immediately without retrying.
echo 3 > "$TMP/altool-fail-count"
if run_package BUILD_NUMBER=44 SONAR_ALTOOL_RETRY_DELAY=0 SONAR_ALTOOL_MAX_ATTEMPTS=3 \
  ALTOOL_FAIL_COUNT_FILE="$TMP/altool-fail-count" \
  ALTOOL_ERROR="ERROR ITMS-90189: Redundant Binary Upload. Invalid CFBundleVersion."; then
  fail "non-transient altool error must fail"
fi
[[ "$(grep -c '^xcrun altool ' "$LOG")" == "1" ]] || \
  fail "non-transient altool error must not retry, got: $(grep -c '^xcrun altool ' "$LOG")"

echo "ios/package-ios_test.sh: all checks passed"

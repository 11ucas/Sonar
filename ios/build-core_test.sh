#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

REPO="$TMP/repo"
BIN="$TMP/bin"
LOG="$TMP/calls.log"
mkdir -p "$REPO/ios" "$BIN"
cp "$ROOT/ios/build-core.sh" "$REPO/ios/build-core.sh"
chmod +x "$REPO/ios/build-core.sh"

cat > "$BIN/go" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'go %s\n' "$*" >> "${CALL_LOG:?}"
STUB

cat > "$BIN/gomobile" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'gomobile %s\n' "$*" >> "${CALL_LOG:?}"
STUB

chmod +x "$BIN/go" "$BIN/gomobile"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

run_build() {
  : > "$LOG"
  PATH="$BIN:$PATH" CALL_LOG="$LOG" SONAR_IOS_GOMOBILE_TARGET="$1" \
    "$REPO/ios/build-core.sh" "$TMP/out/SonarCore.xcframework"
}

: > "$LOG"
(
  unset SONAR_IOS_GOMOBILE_TARGET
  PATH="$BIN:$PATH" CALL_LOG="$LOG" \
    "$REPO/ios/build-core.sh" "$TMP/out/SonarCore.xcframework"
)
grep -q '^gomobile bind -tags=sqlite_fts5 -target=ios -o ' "$LOG" || \
  fail "default target should remain ios, got: $(cat "$LOG")"

run_build "iossimulator/arm64"
grep -q '^gomobile bind -tags=sqlite_fts5 -target=iossimulator/arm64 -o ' "$LOG" || \
  fail "expected simulator slice target, got: $(cat "$LOG")"

run_build "ios/arm64"
grep -q '^gomobile bind -tags=sqlite_fts5 -target=ios/arm64 -o ' "$LOG" || \
  fail "expected device slice target, got: $(cat "$LOG")"

echo "ios/build-core_test.sh: all checks passed"

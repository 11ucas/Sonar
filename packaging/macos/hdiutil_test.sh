#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

mkdir -p "$TMP/bin"
export HDIUTIL_CALLS="$TMP/calls.log"
export HDIUTIL_FAIL_COUNT="$TMP/fail-count"
export SONAR_HDIUTIL_MAX_ATTEMPTS=4
export SONAR_HDIUTIL_RETRY_DELAY=0

cat > "$TMP/bin/hdiutil" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "${HDIUTIL_CALLS:?}"
remaining="$(cat "${HDIUTIL_FAIL_COUNT:?}" 2>/dev/null || echo 0)"
if [[ "$remaining" -gt 0 ]]; then
  echo $((remaining - 1)) > "$HDIUTIL_FAIL_COUNT"
  printf '%s\n' "${HDIUTIL_ERROR:-hdiutil: verify failed - Resource temporarily unavailable}" >&2
  exit 1
fi
echo "hdiutil ok"
FAKE
chmod +x "$TMP/bin/hdiutil"
export PATH="$TMP/bin:$PATH"

# shellcheck source=packaging/macos/hdiutil.sh
source "$ROOT/packaging/macos/hdiutil.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

: > "$HDIUTIL_CALLS"
echo 2 > "$HDIUTIL_FAIL_COUNT"
out="$(HDIUTIL_ERROR="hdiutil: verify failed - Resource temporarily unavailable" hdiutil_retry verify /tmp/test.dmg 2>"$TMP/transient.err")"
[[ "$out" == "hdiutil ok" ]] || fail "expected success after transient retries, got: $out"
[[ "$(wc -l < "$HDIUTIL_CALLS" | tr -d ' ')" == "3" ]] || fail "expected 3 hdiutil attempts, got: $(cat "$HDIUTIL_CALLS")"

: > "$HDIUTIL_CALLS"
echo 5 > "$HDIUTIL_FAIL_COUNT"
if HDIUTIL_ERROR="hdiutil: create failed - No space left on device" hdiutil_retry create /tmp/test.dmg >"$TMP/out" 2>"$TMP/err"; then
  fail "non-transient hdiutil error should fail"
fi
[[ "$(wc -l < "$HDIUTIL_CALLS" | tr -d ' ')" == "1" ]] || fail "non-transient error must not retry"
grep -q "No space left on device" "$TMP/err" || fail "expected hdiutil error output"

: > "$HDIUTIL_CALLS"
echo 10 > "$HDIUTIL_FAIL_COUNT"
if SONAR_HDIUTIL_MAX_ATTEMPTS=3 hdiutil_retry verify /tmp/test.dmg >"$TMP/out" 2>"$TMP/err"; then
  fail "persistent transient error should eventually fail"
fi
[[ "$(wc -l < "$HDIUTIL_CALLS" | tr -d ' ')" == "3" ]] || fail "expected 3 attempts before giving up, got: $(cat "$HDIUTIL_CALLS")"

echo "packaging/macos/hdiutil_test.sh: all checks passed"

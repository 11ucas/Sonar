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

# hdiutil_with_lock serializes concurrent critical sections.
LOCK_DIR="$TMP/lock/hdiutil.lock"
ACTIVE_MARKER="$TMP/active-lock"
OVERLAP_MARKER="$TMP/overlap-detected"
rm -f "$ACTIVE_MARKER" "$OVERLAP_MARKER"

run_locked_worker() {
  local name="$1"
  SONAR_HDIUTIL_LOCK_DIR="$LOCK_DIR" SONAR_HDIUTIL_LOCK_POLL_DELAY=0.05 hdiutil_with_lock bash -c '
    if [[ -f "$1" ]]; then
      echo overlap > "$2"
      exit 1
    fi
    echo "$3" > "$1"
    sleep 0.15
    rm -f "$1"
  ' _ "$ACTIVE_MARKER" "$OVERLAP_MARKER" "$name"
}

run_locked_worker a &
pid_a=$!
run_locked_worker b &
pid_b=$!
wait "$pid_a" || fail "locked worker a failed"
wait "$pid_b" || fail "locked worker b failed"
[[ ! -f "$OVERLAP_MARKER" ]] || fail "hdiutil_with_lock allowed overlapping critical sections"
[[ ! -d "$LOCK_DIR" ]] || fail "hdiutil_with_lock left lock dir behind"

# hdiutil_with_lock reclaims a stale lock left by an exited process.
mkdir -p "$LOCK_DIR"
printf '999999\n' > "$LOCK_DIR/pid"
SONAR_HDIUTIL_LOCK_DIR="$LOCK_DIR" SONAR_HDIUTIL_LOCK_POLL_DELAY=0.05 hdiutil_with_lock true || \
  fail "hdiutil_with_lock should reclaim stale lock"
[[ ! -d "$LOCK_DIR" ]] || fail "hdiutil_with_lock should clean up reclaimed lock"

echo "packaging/macos/hdiutil_test.sh: all checks passed"

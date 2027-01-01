#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

BIN="$TMP/bin"
mkdir -p "$BIN"
KEY="$TMP/AuthKey.p8"
ART="$TMP/Sonar-test.dmg"
printf 'fake-key\n' > "$KEY"
printf 'fake-dmg\n' > "$ART"

cat > "$BIN/uname" <<'STUB'
#!/usr/bin/env bash
if [[ "${1:-}" == "-s" ]]; then
  echo Darwin
  exit 0
fi
/usr/bin/uname "$@"
STUB

cat > "$BIN/xcrun" <<'STUB'
#!/usr/bin/env bash
set -euo pipefail
printf 'xcrun %s\n' "$*" >> "${CALL_LOG:?}"
if [[ "${1:-}" == "notarytool" && "${2:-}" == "submit" ]]; then
  mode="${NOTARY_MODE:?}"
  count_file="${STATE_DIR:?}/submit_count"
  count=0
  [[ -f "$count_file" ]] && count="$(cat "$count_file")"
  count=$((count + 1))
  printf '%s\n' "$count" > "$count_file"
  case "$mode" in
    transient_then_accept)
      if [[ "$count" -eq 1 ]]; then
        echo "Error: HTTP status 503 Service Unavailable (NSURLErrorDomain)" >&2
        exit 1
      fi
      printf '{"id":"sub-ok","status":"Accepted","message":"Processing complete"}\n'
      exit 0
      ;;
    invalid)
      printf '{"id":"sub-bad","status":"Invalid","message":"Processing complete"}\n'
      exit 0
      ;;
    always_transient)
      echo "Error: The request timed out." >&2
      exit 1
      ;;
    accept)
      printf '{"id":"sub-ok","status":"Accepted","message":"Processing complete"}\n'
      exit 0
      ;;
  esac
fi

if [[ "${1:-}" == "notarytool" && "${2:-}" == "log" ]]; then
  printf '{"status":"Invalid","issues":[{"message":"bad signature"}]}\n'
  exit 0
fi

if [[ "${1:-}" == "stapler" && "${2:-}" == "staple" ]]; then
  mode="${STAPLER_MODE:-ok}"
  count_file="${STATE_DIR:?}/staple_count"
  count=0
  [[ -f "$count_file" ]] && count="$(cat "$count_file")"
  count=$((count + 1))
  printf '%s\n' "$count" > "$count_file"
  case "$mode" in
    ok)
      echo "The staple and validate action worked!"
      exit 0
      ;;
    transient_then_ok)
      if [[ "$count" -eq 1 ]]; then
        echo "CloudKit query for Sonar-test.dmg failed due to Error 65" >&2
        exit 65
      fi
      echo "The staple and validate action worked!"
      exit 0
      ;;
    permanent_fail)
      echo "Sonar-test.dmg does not have a valid code signature" >&2
      exit 1
      ;;
  esac
fi

if [[ "${1:-}" == "stapler" && "${2:-}" == "validate" ]]; then
  echo "The validate action worked!"
  exit 0
fi

echo "unexpected xcrun call: $*" >&2
exit 1
STUB

chmod +x "$BIN/uname" "$BIN/xcrun"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

run_case() {
  local notary_mode="$1" stapler_mode="${2:-ok}"
  rm -rf "$TMP/state"
  mkdir -p "$TMP/state"
  : > "$TMP/calls.log"
  (
    export PATH="$BIN:$PATH"
    export CALL_LOG="$TMP/calls.log"
    export STATE_DIR="$TMP/state"
    export NOTARY_MODE="$notary_mode"
    export STAPLER_MODE="$stapler_mode"
    export SONAR_NOTARY_KEY_PATH="$KEY"
    export SONAR_NOTARY_KEY_ID="KEYID123"
    export SONAR_NOTARY_ISSUER_ID="ISSUER123"
    export SONAR_NOTARY_MAX_ATTEMPTS=3
    export SONAR_NOTARY_RETRY_DELAY=0
    export SONAR_STAPLER_MAX_ATTEMPTS=3
    export SONAR_STAPLER_RETRY_DELAY=0
    "$ROOT/packaging/macos/notarize.sh" "$ART"
  ) > "$TMP/out" 2>&1
}

# 1. Transient notarytool error retries and succeeds.
run_case transient_then_accept ok || { cat "$TMP/out" >&2; fail "transient notary error should retry and succeed"; }
[[ "$(grep -c '^xcrun notarytool submit ' "$TMP/calls.log")" == "2" ]] || \
  fail "expected 2 notarytool submit attempts, got: $(cat "$TMP/calls.log")"

# 2. Apple Invalid rejection fails immediately without retrying and fetches log.
if run_case invalid ok; then
  fail "Invalid notarization status must fail"
fi
[[ "$(grep -c '^xcrun notarytool submit ' "$TMP/calls.log")" == "1" ]] || \
  fail "Invalid notarization status must not retry, got: $(cat "$TMP/calls.log")"
grep -q '^xcrun notarytool log sub-bad ' "$TMP/calls.log" || \
  fail "expected notarytool log lookup on Invalid status"

# 3. Exhausted transient notary errors fail after max attempts.
if run_case always_transient ok; then
  fail "persistent transient notary error should fail"
fi
[[ "$(grep -c '^xcrun notarytool submit ' "$TMP/calls.log")" == "3" ]] || \
  fail "expected 3 notarytool submit attempts before failing"

# 4. Transient stapler Error 65 / CloudKit error retries and succeeds.
run_case accept transient_then_ok || { cat "$TMP/out" >&2; fail "transient stapler error should retry and succeed"; }
[[ "$(grep -c '^xcrun stapler staple ' "$TMP/calls.log")" == "2" ]] || \
  fail "expected 2 stapler staple attempts, got: $(cat "$TMP/calls.log")"
grep -q '^xcrun stapler validate ' "$TMP/calls.log" || \
  fail "expected stapler validate after retry success"

# 5. Permanent stapler error fails immediately without retrying.
if run_case accept permanent_fail; then
  fail "permanent stapler error must fail"
fi
[[ "$(grep -c '^xcrun stapler staple ' "$TMP/calls.log")" == "1" ]] || \
  fail "permanent stapler error must not retry"

echo "packaging/macos/notarize_test.sh: all checks passed"

#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT

BIN="$TMP/bin"
mkdir -p "$BIN"

cat > "$BIN/gh" <<'FAKE'
#!/usr/bin/env bash
set -euo pipefail
printf '%s\n' "$*" >> "${GH_CALLS:?}"
if [[ "${1:-}" == "api" ]]; then
  if [[ -f "${GH_API_FAIL:?}" ]]; then
    exit 1
  fi
  cat "${GH_CURRENT_SHA:?}"
  exit 0
fi
if [[ "${1:-}" == "run" && "${2:-}" == "view" ]]; then
  shift 3
  field=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --json) field="$2"; shift 2 ;;
      --jq|--repo) shift 2 ;;
      *) shift ;;
    esac
  done
  case "$field" in
    attempt) cat "${GH_RUN_ATTEMPT:?}" ;;
    jobs) cat "${GH_RUN_JOBS:?}" ;;
    *) echo "" ;;
  esac
  exit 0
fi
if [[ "${1:-}" == "issue" && "${2:-}" == "comment" ]]; then
  shift 2
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --body)
        printf '%s\n' "$2" >> "${GH_COMMENTS:?}"
        shift 2
        ;;
      --repo)
        shift 2
        ;;
      *)
        shift
        ;;
    esac
  done
  exit 0
fi
echo "unexpected gh call: $*" >&2
exit 1
FAKE
chmod +x "$BIN/gh"

export PATH="$BIN:$PATH"
export GITHUB_REPOSITORY="example/sonar"
export GH_CALLS="$TMP/calls.log"
export GH_COMMENTS="$TMP/comments.log"
export GH_CURRENT_SHA="$TMP/current-sha"
export GH_API_FAIL="$TMP/api-fail"
export GH_RUN_ATTEMPT="$TMP/run-attempt"
export GH_RUN_JOBS="$TMP/run-jobs"
export RELEASE_ISSUE=606
export RUN_URL="https://example.test/runs/1"
export UNIT_TESTS_RESULT=failure
export E2E_RESULT=skipped
export PREVERSION_RESULT=skipped

SHA_A="aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
SHA_B="bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

reset_state() {
  : > "$GH_CALLS"
  : > "$GH_COMMENTS"
  rm -f "$GH_API_FAIL"
}

reset_state
printf '%s\n' "$SHA_A" > "$GH_CURRENT_SHA"
TRIGGERED_SHA="$SHA_A" COMMIT_SHORT="aaaaaaa" "$ROOT/packaging/release-gate-notify.sh" > "$TMP/out" 2>&1 || \
  fail "current commit failure should comment"
grep -q "issue comment 606 --repo example/sonar" "$GH_CALLS" || fail "expected issue comment on current commit"
grep -q "aaaaaaa" "$GH_COMMENTS" || fail "expected short commit in comment"
grep -q "全量单元测试：\`failure\`" "$GH_COMMENTS" || fail "expected unit test result in comment"
grep -q "https://example.test/runs/1" "$GH_COMMENTS" || fail "expected run URL in comment"

reset_state
printf '%s\n' "$SHA_B" > "$GH_CURRENT_SHA"
TRIGGERED_SHA="$SHA_A" COMMIT_SHORT="aaaaaaa" "$ROOT/packaging/release-gate-notify.sh" > "$TMP/out" 2>&1 || \
  fail "superseded failure should exit cleanly"
[[ ! -s "$GH_COMMENTS" ]] || fail "superseded failure must not comment"
grep -q "superseded" "$TMP/out" || fail "expected superseded log message"

reset_state
printf '%s\n' "$SHA_A" > "$GH_CURRENT_SHA"
touch "$GH_API_FAIL"
TRIGGERED_SHA="$SHA_A" COMMIT_SHORT="aaaaaaa" "$ROOT/packaging/release-gate-notify.sh" > "$TMP/out" 2>&1 || \
  fail "API failure should fall back to commenting"
grep -q "aaaaaaa" "$GH_COMMENTS" || fail "expected fallback comment when branch lookup fails"

# Transient runner failure with retries remaining skips premature failure comment.
reset_state
printf '%s\n' "$SHA_A" > "$GH_CURRENT_SHA"
printf '1\n' > "$GH_RUN_ATTEMPT"
printf 'unit-tests / test-and-build\tsuccess\t8\nunit-tests / macos-native-tags\tcancelled\t0\nunit-tests / pr-gate\tfailure\t5\n' > "$GH_RUN_JOBS"
RUN_ID=999 MAX_RELEASE_GATE_ATTEMPTS=4 TRIGGERED_SHA="$SHA_A" COMMIT_SHORT="aaaaaaa" \
  "$ROOT/packaging/release-gate-notify.sh" > "$TMP/out" 2>&1 || \
  fail "transient failure with retries remaining should exit cleanly"
[[ ! -s "$GH_COMMENTS" ]] || fail "transient failure with retries remaining must not comment"
grep -q "skipping premature failure comment" "$TMP/out" || fail "expected transient skip log message"

# Transient runner failure after exhausting retries DOES comment.
reset_state
printf '%s\n' "$SHA_A" > "$GH_CURRENT_SHA"
printf '4\n' > "$GH_RUN_ATTEMPT"
printf 'unit-tests / test-and-build\tsuccess\t8\nunit-tests / macos-native-tags\tcancelled\t0\nunit-tests / pr-gate\tfailure\t5\n' > "$GH_RUN_JOBS"
RUN_ID=999 MAX_RELEASE_GATE_ATTEMPTS=4 TRIGGERED_SHA="$SHA_A" COMMIT_SHORT="aaaaaaa" \
  "$ROOT/packaging/release-gate-notify.sh" > "$TMP/out" 2>&1 || \
  fail "exhausted transient failure should comment"
grep -q "aaaaaaa" "$GH_COMMENTS" || fail "expected comment when retries are exhausted"

# Real test failure immediately comments even on attempt 1.
reset_state
printf '%s\n' "$SHA_A" > "$GH_CURRENT_SHA"
printf '1\n' > "$GH_RUN_ATTEMPT"
printf 'unit-tests / test-and-build\tfailure\t6\nunit-tests / macos-native-tags\tsuccess\t10\nunit-tests / pr-gate\tfailure\t5\n' > "$GH_RUN_JOBS"
RUN_ID=999 MAX_RELEASE_GATE_ATTEMPTS=4 TRIGGERED_SHA="$SHA_A" COMMIT_SHORT="aaaaaaa" \
  "$ROOT/packaging/release-gate-notify.sh" > "$TMP/out" 2>&1 || \
  fail "real failure should comment immediately"
grep -q "aaaaaaa" "$GH_COMMENTS" || fail "expected immediate comment on real test failure"

echo "packaging/release-gate-notify_test.sh: all checks passed"

#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export GITHUB_REPOSITORY="example/sonar"
export REPO="$GITHUB_REPOSITORY"
export RETRY_BACKOFF_SECONDS=0
export RETRY_POLL_INTERVAL=0
export RETRY_POLL_ATTEMPTS=5

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
export FAKE_GH_DIR="$tmp/gh"
mkdir -p "$FAKE_GH_DIR/runs" "$tmp/bin"

cat > "$tmp/bin/gh" <<'FAKE_GH'
#!/usr/bin/env bash
set -euo pipefail
dir="${FAKE_GH_DIR:?}"
printf '%s\n' "$*" >> "$dir/calls.log"

if [[ "${1:-} ${2:-}" == "run rerun" ]]; then
  id="$3"
  if [[ -f "$dir/runs/$id/rerun_fail" ]]; then
    exit 1
  fi
  if [[ -f "$dir/runs/$id/rerun_stuck" ]]; then
    exit 0
  fi
  meta="$dir/runs/$id/meta"
  read -r status conclusion attempt < "$meta"
  attempt=$((attempt + 1))
  printf '%s %s %s\n' "completed" "success" "$attempt" > "$meta"
  exit 0
fi

if [[ "${1:-} ${2:-}" == "run view" ]]; then
  id="$3"
  shift 3
  jsonfield=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --json) jsonfield="$2"; shift 2 ;;
      --jq|--repo) shift 2 ;;
      *) shift ;;
    esac
  done
  meta="$dir/runs/$id/meta"
  read -r status conclusion attempt < "$meta"
  case "$jsonfield" in
    status) echo "$status" ;;
    conclusion) echo "$conclusion" ;;
    attempt) echo "$attempt" ;;
    jobs) cat "$dir/runs/$id/jobs" ;;
    *) echo "" ;;
  esac
  exit 0
fi

if [[ "${1:-} ${2:-}" == "run watch" ]]; then
  id="$3"
  if [[ -f "$dir/runs/$id/watch_transition" ]]; then
    read -r status conclusion < "$dir/runs/$id/watch_transition"
    meta="$dir/runs/$id/meta"
    read -r _old_status _old_conclusion attempt < "$meta"
    printf '%s %s %s\n' "$status" "$conclusion" "$attempt" > "$meta"
  fi
  exit 0
fi

echo "unexpected gh call: $*" >&2
exit 1
FAKE_GH
chmod +x "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH"

# shellcheck source=packaging/release-retry.sh
source "$ROOT/packaging/release-retry.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

make_run() {
  local id="$1" status="$2" conclusion="$3" attempt="${4:-1}"
  mkdir -p "$FAKE_GH_DIR/runs/$id"
  printf '%s %s %s\n' "$status" "$conclusion" "$attempt" > "$FAKE_GH_DIR/runs/$id/meta"
  : > "$FAKE_GH_DIR/runs/$id/jobs"
}

add_job() {
  local id="$1" name="$2" conclusion="$3" steps="${4:-}"
  if [[ -n "$steps" ]]; then
    printf '%s\t%s\t%s\n' "$name" "$conclusion" "$steps" >> "$FAKE_GH_DIR/runs/$id/jobs"
  else
    printf '%s\t%s\n' "$name" "$conclusion" >> "$FAKE_GH_DIR/runs/$id/jobs"
  fi
}

# Transient stable release failure: macOS runner abandoned/cancelled, publish skipped.
make_run r_mac completed failure 1
add_job r_mac "publish-stable / package-macos" cancelled
add_job r_mac "publish-stable / package-linux" success
add_job r_mac "publish-stable / package-windows" success
add_job r_mac "publish-stable / package-android" success
add_job r_mac "publish-stable / publish" skipped
workflow_run_failure_is_transient r_mac || fail "cancelled package-macos with skipped publish should be transient"

# notify-failure mirror is ignored when upstream job was transient.
make_run r_notify completed failure 1
add_job r_notify "unit-tests / macos-native-tags" cancelled
add_job r_notify "unit-tests / pr-gate" failure
add_job r_notify "notify-failure" failure
workflow_run_failure_is_transient r_notify || fail "notify-failure + pr-gate mirrors should not mask transient failure"

# Real build failure is never transient.
make_run r_real completed failure 1
add_job r_real "publish-stable / package-macos" cancelled
add_job r_real "publish-stable / package-windows" failure
if workflow_run_failure_is_transient r_real; then
  fail "real package-windows failure must not be treated as transient"
fi

# rerun_failed_workflow_run succeeds and waits for attempt increment.
make_run r_ok completed failure 1
rerun_failed_workflow_run r_ok || fail "rerun_failed_workflow_run should succeed when attempt increments"
[[ "$(workflow_run_attempt_count r_ok)" == "2" ]] || fail "expected attempt to advance to 2"
grep -q "run rerun r_ok --failed" "$FAKE_GH_DIR/calls.log" || fail "expected gh run rerun --failed call"

# rerun_failed_workflow_run returns non-zero if gh rejects --failed.
make_run r_rej completed cancelled 1
touch "$FAKE_GH_DIR/runs/r_rej/rerun_fail"
if rerun_failed_workflow_run r_rej; then
  fail "rerun_failed_workflow_run should fail when gh run rerun rejects"
fi

# rerun_failed_workflow_run returns non-zero if attempt never advances.
make_run r_stuck completed failure 1
touch "$FAKE_GH_DIR/runs/r_stuck/rerun_stuck"
if rerun_failed_workflow_run r_stuck; then
  fail "rerun_failed_workflow_run should fail when attempt never increments"
fi

# wait_for_workflow_run_completed retries an early watch return until completed.
make_run r_watch in_progress none 1
printf 'completed success\n' > "$FAKE_GH_DIR/runs/r_watch/watch_transition"
if ! WORKFLOW_WATCH_MAX_ATTEMPTS=2 WORKFLOW_WATCH_RETRY_DELAY=0 wait_for_workflow_run_completed r_watch; then
  fail "wait_for_workflow_run_completed should accept completed status after watch"
fi

# wait_for_workflow_run_completed fails when the run never reaches completed.
make_run r_watch_stuck in_progress none 1
if WORKFLOW_WATCH_MAX_ATTEMPTS=2 WORKFLOW_WATCH_RETRY_DELAY=0 wait_for_workflow_run_completed r_watch_stuck; then
  fail "wait_for_workflow_run_completed should fail when run stays in_progress"
fi

# Zero-step runner startup failure is classified as transient.
make_run r_zero_step completed failure 1
add_job r_zero_step "unit-tests / test-and-build" success 8
add_job r_zero_step "unit-tests / macos-native-tags" failure 0
add_job r_zero_step "unit-tests / pr-gate" failure 5
if ! workflow_run_failure_is_transient r_zero_step; then
  fail "zero-step failure should be treated as transient runner startup failure"
fi

# Real failure with executed steps must not be treated as transient.
make_run r_real_steps completed failure 1
add_job r_real_steps "unit-tests / test-and-build" failure 4
add_job r_real_steps "unit-tests / macos-native-tags" cancelled 0
if workflow_run_failure_is_transient r_real_steps; then
  fail "failure with executed steps must not be treated as transient"
fi

echo "ok"

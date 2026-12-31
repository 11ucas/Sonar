#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export GITHUB_REPOSITORY="example/sonar"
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

if [[ "${1:-} ${2:-}" == "workflow run" ]]; then
  if [[ -s "$dir/next_dispatch" ]]; then
    id="$(head -n 1 "$dir/next_dispatch")"
    tail -n +2 "$dir/next_dispatch" > "$dir/next_dispatch.tmp" || true
    mv "$dir/next_dispatch.tmp" "$dir/next_dispatch"
    { printf '%s\n' "$id"; cat "$dir/active" 2>/dev/null || true; } > "$dir/active.tmp"
    mv "$dir/active.tmp" "$dir/active"
    # Real gh prints the created run URL on stdout; make sure callers never capture it as an id.
    printf 'https://github.com/example/sonar/actions/runs/%s\n' "$id"
  fi
  exit 0
fi

if [[ "${1:-} ${2:-}" == "run rerun" ]]; then
  id="$3"
  if [[ -f "$dir/runs/$id/rerun_fail" ]]; then
    exit 1
  fi
  meta="$dir/runs/$id/meta"
  read -r sha status conclusion url attempt < "$meta"
  next_conclusion="success"
  if [[ -s "$dir/runs/$id/next_rerun" ]]; then
    next_conclusion="$(head -n 1 "$dir/runs/$id/next_rerun")"
    tail -n +2 "$dir/runs/$id/next_rerun" > "$dir/runs/$id/next_rerun.tmp" || true
    mv "$dir/runs/$id/next_rerun.tmp" "$dir/runs/$id/next_rerun"
  fi
  attempt=$((attempt + 1))
  printf '%s %s %s %s %s\n' "$sha" "completed" "$next_conclusion" "$url" "$attempt" > "$meta"
  if [[ "$next_conclusion" == "success" && -f "$dir/runs/$id/jobs_after_rerun" ]]; then
    cp "$dir/runs/$id/jobs_after_rerun" "$dir/runs/$id/jobs"
  fi
  exit 0
fi

if [[ "${1:-} ${2:-}" == "run list" ]]; then
  shift 2
  sha=""
  limit=20
  jqexpr=""
  workflow=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --commit) sha="$2"; shift 2 ;;
      --limit) limit="$2"; shift 2 ;;
      --jq) jqexpr="$2"; shift 2 ;;
      --workflow) workflow="$2"; shift 2 ;;
      --repo|--branch|--event|--json|--status) shift 2 ;;
      *) shift ;;
    esac
  done
  if [[ "$workflow" == "release-pr.yml" ]]; then
    cat "$dir/release_pr_running" 2>/dev/null || echo 0
    exit 0
  fi
  ids=""
  while IFS= read -r id; do
    [[ -n "$id" ]] || continue
    meta="$dir/runs/$id/meta"
    [[ -f "$meta" ]] || continue
    read -r run_sha _ < "$meta"
    if [[ -n "$sha" && "$run_sha" != "$sha" ]]; then continue; fi
    ids+="$id"$'\n'
  done < "$dir/active"
  if [[ -n "$ids" ]]; then
    ids="$(printf '%s' "$ids" | head -n "$limit")"
  fi
  if [[ "$jqexpr" == *"length"* ]]; then
    if [[ -n "$ids" ]]; then
      printf '%s\n' "$ids" | wc -l | tr -d ' '
    else
      echo 0
    fi
  else
    printf '%s\n' "$ids" | head -n 1
  fi
  exit 0
fi

if [[ "${1:-} ${2:-}" == "run view" ]]; then
  id="$3"
  shift 3
  jsonfield=""
  jqexpr=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --json) jsonfield="$2"; shift 2 ;;
      --jq) jqexpr="$2"; shift 2 ;;
      --repo) shift 2 ;;
      *) shift ;;
    esac
  done
  meta="$dir/runs/$id/meta"
  read -r sha status conclusion url attempt < "$meta"
  if [[ "$jsonfield" == "conclusion" && "$status" != "completed" ]]; then
    echo "conclusion read while $status" > "$dir/conclusion_while_running"
  fi
  case "$jsonfield" in
    status) echo "$status" ;;
    conclusion) echo "$conclusion" ;;
    url) echo "$url" ;;
    attempt) echo "${attempt:-1}" ;;
    jobs)
      if [[ "$jqexpr" == *".url"* ]]; then
        cat "$dir/runs/$id/jobs"
      else
        cut -f1,2 "$dir/runs/$id/jobs"
      fi
      ;;
    *) echo "" ;;
  esac
  exit 0
fi

if [[ "${1:-}" == "run" && "${2:-}" == "watch" ]]; then
  id="$3"
  if [[ -s "$dir/runs/$id/watch_effects" ]]; then
    effect="$(head -n 1 "$dir/runs/$id/watch_effects")"
    tail -n +2 "$dir/runs/$id/watch_effects" > "$dir/runs/$id/watch_effects.tmp" || true
    mv "$dir/runs/$id/watch_effects.tmp" "$dir/runs/$id/watch_effects"
    read -r new_status new_conclusion <<< "$effect"
    read -r sha _old_status _old_conclusion url attempt < "$dir/runs/$id/meta"
    printf '%s %s %s %s %s\n' "$sha" "${new_status:-in_progress}" "${new_conclusion:-}" "$url" "$attempt" > "$dir/runs/$id/meta"
  fi
  exit 0
fi

if [[ "${1:-}" == "api" ]]; then
  state=""
  context=""
  shift
  while [[ $# -gt 0 ]]; do
    case "$1" in
      -f)
        keyval="$2"
        shift 2
        case "$keyval" in
          state=*) state="${keyval#state=}" ;;
          context=*) context="${keyval#context=}" ;;
        esac
        ;;
      --method) shift 2 ;;
      *) shift ;;
    esac
  done
  printf '%s %s\n' "$state" "$context" >> "$dir/statuses.log"
  exit 0
fi

if [[ "${1:-} ${2:-}" == "issue list" ]]; then
  if [[ -s "$dir/release_issue" ]]; then
    cat "$dir/release_issue"
  fi
  exit 0
fi

echo "unexpected gh call: $*" >&2
exit 1
FAKE_GH
chmod +x "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH"

# shellcheck source=packaging/release-schedule.sh
source "$ROOT/packaging/release-schedule.sh"

comment_release_issue() {
  local issue_num="$1" body="$2"
  printf '%s\n' "$body" >> "$FAKE_GH_DIR/comments.log"
}

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

reset_state() {
  rm -rf "$FAKE_GH_DIR"
  mkdir -p "$FAKE_GH_DIR/runs"
  : > "$FAKE_GH_DIR/active"
  : > "$FAKE_GH_DIR/next_dispatch"
  : > "$FAKE_GH_DIR/calls.log"
  : > "$FAKE_GH_DIR/statuses.log"
  : > "$FAKE_GH_DIR/comments.log"
  echo 0 > "$FAKE_GH_DIR/release_pr_running"
  echo 292 > "$FAKE_GH_DIR/release_issue"
}

create_run() {
  local id="$1" sha="$2" status="$3" conclusion="$4" url="${5:-https://example.test/runs/$1}" attempt="${6:-1}"
  mkdir -p "$FAKE_GH_DIR/runs/$id"
  printf '%s %s %s %s %s\n' "$sha" "$status" "$conclusion" "$url" "$attempt" > "$FAKE_GH_DIR/runs/$id/meta"
  : > "$FAKE_GH_DIR/runs/$id/jobs"
}

new_run() {
  create_run "$@"
  { printf '%s\n' "$1"; cat "$FAKE_GH_DIR/active"; } > "$FAKE_GH_DIR/active.tmp"
  mv "$FAKE_GH_DIR/active.tmp" "$FAKE_GH_DIR/active"
}

add_job() {
  local id="$1" name="$2" conclusion="$3"
  local url="${4:-https://example.test/jobs/$1}"
  printf '%s\t%s\t%s\n' "$name" "$conclusion" "$url" >> "$FAKE_GH_DIR/runs/$id/jobs"
}

add_passing_jobs() {
  local id="$1"
  add_job "$id" "unit-tests / test-and-build" success
  add_job "$id" "unit-tests / connectivity" success
  add_job "$id" "unit-tests / macos-native-tags" success
}

SHA="1111111111111111111111111111111111111111"

# --- transient failure classification -------------------------------------

reset_state
new_run r1 "$SHA" completed failure
add_job r1 "e2e / e2e-macos" cancelled
add_job r1 "unit-tests / test-and-build" success
add_job r1 "unit-tests / pr-gate" success
release_gate_failure_is_transient r1 || fail "cancelled macOS job should be transient"

reset_state
new_run r2 "$SHA" completed failure
add_job r2 "unit-tests / macos-native-tags" cancelled
add_job r2 "unit-tests / pr-gate" failure
add_job r2 "unit-tests / test-and-build" success
release_gate_failure_is_transient r2 || fail "pr-gate mirror of a cancelled job should still be transient"

reset_state
new_run r3 "$SHA" completed failure
add_job r3 "e2e / e2e-macos" cancelled
add_job r3 "unit-tests / windows-unit-tests" failure
add_job r3 "unit-tests / pr-gate" failure
if release_gate_failure_is_transient r3; then
  fail "real test failure must not be treated as transient"
fi

reset_state
new_run r4 "$SHA" completed failure
add_job r4 "prepare" failure
if release_gate_failure_is_transient r4; then
  fail "prepare failure must not be treated as transient"
fi

# --- transient failure prefers incremental rerun --failed -----------------

reset_state
new_run r1 "$SHA" completed failure
add_job r1 "unit-tests / test-and-build" success
add_job r1 "unit-tests / connectivity" success
add_job r1 "unit-tests / macos-native-tags" cancelled
add_job r1 "unit-tests / pr-gate" failure
cat > "$FAKE_GH_DIR/runs/r1/jobs_after_rerun" <<'JOBS'
unit-tests / test-and-build	success	https://example.test/jobs/r1
unit-tests / connectivity	success	https://example.test/jobs/r1
unit-tests / macos-native-tags	success	https://example.test/jobs/r1
JOBS
printf 'success\n' > "$FAKE_GH_DIR/runs/r1/next_rerun"
if ! verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  cat "$tmp/out" >&2
  fail "transient failure should rerun failed jobs and succeed"
fi
grep -q "run rerun r1 --failed" "$FAKE_GH_DIR/calls.log" || fail "expected incremental rerun --failed"
if grep -q "workflow run release-gate.yml" "$FAKE_GH_DIR/calls.log"; then
  fail "incremental rerun should not dispatch a brand new workflow run"
fi
grep -q "success release-gate" "$FAKE_GH_DIR/statuses.log" || fail "expected release-gate success status mirrored"
grep -q "success macos-native-tags" "$FAKE_GH_DIR/statuses.log" || fail "expected macOS job success status mirrored"
[[ ! -s "$FAKE_GH_DIR/comments.log" ]] || fail "passing retry should not comment a failure"

# --- falls back to fresh dispatch when rerun --failed is rejected ---------

reset_state
new_run r1 "$SHA" completed cancelled
add_job r1 "unit-tests / macos-native-tags" cancelled
add_passing_jobs r1
touch "$FAKE_GH_DIR/runs/r1/rerun_fail"
create_run r2 "$SHA" completed success
add_passing_jobs r2
printf 'r2\n' > "$FAKE_GH_DIR/next_dispatch"
if ! verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  cat "$tmp/out" >&2
  fail "rejected rerun should fall back to dispatching a fresh run"
fi
grep -q "run rerun r1 --failed" "$FAKE_GH_DIR/calls.log" || fail "expected rerun attempt first"
grep -q "workflow run release-gate.yml" "$FAKE_GH_DIR/calls.log" || fail "expected fallback dispatch"
grep -q "success release-gate" "$FAKE_GH_DIR/statuses.log" || fail "expected release-gate success status mirrored"

# --- real failure is not retried -----------------------------------------

reset_state
new_run r1 "$SHA" completed failure
add_job r1 "e2e / e2e-macos" cancelled
add_job r1 "unit-tests / windows-unit-tests" failure
add_job r1 "unit-tests / pr-gate" failure
if verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  fail "real failure should block the release"
fi
if grep -Eq "(run rerun|workflow run release-gate.yml)" "$FAKE_GH_DIR/calls.log"; then
  fail "real failure must not retry"
fi
grep -q "18:00 自动发版已阻断" "$FAKE_GH_DIR/comments.log" || fail "expected failure comment"
grep -q "failure release-gate" "$FAKE_GH_DIR/statuses.log" || fail "expected failure status mirrored"

# --- retry cap per SHA (counts rerun attempts) ----------------------------

reset_state
new_run r1 "$SHA" completed failure "https://example.test/runs/r1" 4
add_job r1 "publish-preversion / package-macos" cancelled
if verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  fail "max attempts should block the release"
fi
if grep -Eq "(run rerun|workflow run release-gate.yml)" "$FAKE_GH_DIR/calls.log"; then
  fail "must not retry after reaching max attempts"
fi

# --- retry cap per schedule run -------------------------------------------

reset_state
new_run r1 "$SHA" completed failure
add_job r1 "publish-preversion / package-macos" cancelled
printf 'failure\nfailure\n' > "$FAKE_GH_DIR/runs/r1/next_rerun"
if verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  fail "repeated transient failures should block the release"
fi
retries="$(grep -c "run rerun r1 --failed" "$FAKE_GH_DIR/calls.log" || true)"
[[ "$retries" == "2" ]] || fail "expected 2 retries per schedule run, got $retries"
grep -q "已自动重试：2 次（共 3 次尝试）" "$FAKE_GH_DIR/comments.log" || fail "expected retry note in failure comment"

# --- no existing run dispatches one ---------------------------------------

reset_state
create_run r1 "$SHA" completed success
add_passing_jobs r1
printf 'r1\n' > "$FAKE_GH_DIR/next_dispatch"
if ! verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  cat "$tmp/out" >&2
  fail "missing gate run should be dispatched and pass"
fi
grep -q "workflow run release-gate.yml" "$FAKE_GH_DIR/calls.log" || fail "expected dispatch when no run exists"
grep -q "success release-gate" "$FAKE_GH_DIR/statuses.log" || fail "expected success status mirrored"

# --- stable release.yml retries transient macOS runner failure ------------

reset_state
create_run rel1 "$SHA" completed failure
add_job rel1 "publish-stable / package-macos" cancelled
add_job rel1 "publish-stable / package-linux" success
add_job rel1 "publish-stable / package-windows" success
add_job rel1 "publish-stable / package-android" success
add_job rel1 "publish-stable / publish" skipped
printf 'rel1\n' > "$FAKE_GH_DIR/next_dispatch"
printf 'success\n' > "$FAKE_GH_DIR/runs/rel1/next_rerun"
if ! watch_release_workflow 572 > "$tmp/out" 2>&1; then
  cat "$tmp/out" >&2
  fail "stable release transient macOS failure should rerun failed jobs and pass"
fi
grep -q "workflow run release.yml" "$FAKE_GH_DIR/calls.log" || fail "expected initial release.yml dispatch"
grep -q "run rerun rel1 --failed" "$FAKE_GH_DIR/calls.log" || fail "expected rerun --failed on release.yml"
[[ ! -s "$FAKE_GH_DIR/comments.log" ]] || fail "recovered stable release should not comment failure"

# --- stable release.yml does not retry real failures ----------------------

reset_state
create_run rel2 "$SHA" completed failure
add_job rel2 "publish-stable / package-windows" failure
add_job rel2 "publish-stable / publish" skipped
printf 'rel2\n' > "$FAKE_GH_DIR/next_dispatch"
if watch_release_workflow 572 > "$tmp/out" 2>&1; then
  fail "real stable release failure must fail"
fi
if grep -q "run rerun" "$FAKE_GH_DIR/calls.log"; then
  fail "real stable release failure must not rerun"
fi
grep -q "正式版发布流水线失败" "$FAKE_GH_DIR/comments.log" || fail "expected stable release failure comment"

# --- stable release.yml stops after MAX_RELEASE_ATTEMPTS ------------------

reset_state
create_run rel3 "$SHA" completed failure
add_job rel3 "publish-stable / package-macos" cancelled
add_job rel3 "publish-stable / publish" skipped
printf 'rel3\n' > "$FAKE_GH_DIR/next_dispatch"
printf 'failure\nfailure\n' > "$FAKE_GH_DIR/runs/rel3/next_rerun"
if watch_release_workflow 572 > "$tmp/out" 2>&1; then
  fail "exhausted release retries must fail"
fi
rel_retries="$(grep -c "run rerun rel3 --failed" "$FAKE_GH_DIR/calls.log" || true)"
[[ "$rel_retries" == "2" ]] || fail "expected 2 release retries (3 total attempts), got $rel_retries"
grep -q "已自动重试 2 次" "$FAKE_GH_DIR/comments.log" || fail "expected retry count in release failure comment"

# --- release-gate-status.sh mirrors verdicts ------------------------------

reset_state
new_run r1 "$SHA" completed success
add_passing_jobs r1
"$ROOT/packaging/release-gate-status.sh" r1 "$SHA" >/dev/null || fail "passing status mirror should exit 0"
[[ "$(grep -c '^success ' "$FAKE_GH_DIR/statuses.log")" == "5" ]] || fail "expected 5 success statuses, got: $(cat "$FAKE_GH_DIR/statuses.log")"

reset_state
new_run r2 "$SHA" completed failure
add_job r2 "unit-tests / test-and-build" success
add_job r2 "unit-tests / connectivity" success
add_job r2 "unit-tests / macos-native-tags" cancelled
if "$ROOT/packaging/release-gate-status.sh" r2 "$SHA" >/dev/null 2>&1; then
  fail "failed gate status mirror should exit non-zero"
fi
grep -q "failure macos-native-tags" "$FAKE_GH_DIR/statuses.log" || fail "cancelled job should be mirrored as failure"
grep -q "failure release-gate" "$FAKE_GH_DIR/statuses.log" || fail "aggregate status should be mirrored as failure"

reset_state
new_run r3 "$SHA" completed success
add_job r3 "unit-tests / test-and-build" success
add_job r3 "unit-tests / connectivity" success
if "$ROOT/packaging/release-gate-status.sh" r3 "$SHA" >/dev/null 2>&1; then
  fail "missing required job should fail the status mirror"
fi
grep -q "failure macos-native-tags" "$FAKE_GH_DIR/statuses.log" || fail "missing job should be marked failure"

# --- wait_until_release_pr_idle waits 90 minutes and comments on timeout ---

reset_state
(
  unset RELEASE_PR_IDLE_POLL_ATTEMPTS RELEASE_PR_IDLE_POLL_INTERVAL RELEASE_PR_IDLE_TIMEOUT_MINUTES
  sleep() { :; }
  release_pr_running() {
    local count=0
    if [[ -f "$FAKE_GH_DIR/pr_polls" ]]; then
      count="$(cat "$FAKE_GH_DIR/pr_polls")"
    fi
    echo $((count + 1)) > "$FAKE_GH_DIR/pr_polls"
    echo 1
  }
  if wait_until_release_pr_idle > "$tmp/out" 2>&1; then
    echo "FAIL: expected release-pr idle wait to time out" >&2
    exit 1
  fi
) || fail "wait_until_release_pr_idle should wait 90 minutes before timing out"
[[ "$(cat "$FAKE_GH_DIR/pr_polls" 2>/dev/null || echo 0)" == "360" ]] || \
  fail "expected 360 polls for 90 minutes at 15s, got $(cat "$FAKE_GH_DIR/pr_polls" 2>/dev/null || echo 0)"
grep -q "等待超时" "$FAKE_GH_DIR/comments.log" || fail "expected timeout comment on release issue"
grep -q "90 分钟" "$FAKE_GH_DIR/comments.log" || fail "expected 90 minute mention in timeout comment"

# --- early gh run watch return does not misjudge Release Gate --------------

reset_state
new_run r1 "$SHA" in_progress none "https://example.test/runs/r1" 1
add_passing_jobs r1
printf 'in_progress none\ncompleted success\n' > "$FAKE_GH_DIR/runs/r1/watch_effects"
export WORKFLOW_WATCH_MAX_ATTEMPTS=4
export WORKFLOW_WATCH_RETRY_DELAY=0
if ! verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  cat "$tmp/out" >&2
  fail "early watch return should keep waiting until completed"
fi
[[ ! -f "$FAKE_GH_DIR/conclusion_while_running" ]] || fail "must not read conclusion before completed"
[[ "$(grep -c 'run watch r1' "$FAKE_GH_DIR/calls.log")" == "2" ]] || fail "expected two watch attempts"
grep -q "success release-gate" "$FAKE_GH_DIR/statuses.log" || fail "expected success status after completion"

# --- unconfirmed completion is not misclassified as a failed conclusion ----

reset_state
new_run r1 "$SHA" in_progress none "https://example.test/runs/r1" 1
printf 'in_progress none\nin_progress none\n' > "$FAKE_GH_DIR/runs/r1/watch_effects"
export WORKFLOW_WATCH_MAX_ATTEMPTS=2
if verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  fail "run stuck in progress should not be reported as passed"
fi
[[ ! -f "$FAKE_GH_DIR/conclusion_while_running" ]] || fail "must not judge conclusion while run is still in progress"
grep -q "无法确认 Release Gate 完成" "$FAKE_GH_DIR/comments.log" || fail "expected unconfirmed-completion comment"
if grep -q "结论：" "$FAKE_GH_DIR/comments.log"; then
  fail "must not report a failure conclusion for an unconfirmed run"
fi

# --- early gh run watch return does not misjudge stable release ------------

reset_state
create_run rel_early "$SHA" in_progress none "https://example.test/runs/rel_early" 1
printf 'in_progress none\ncompleted success\n' > "$FAKE_GH_DIR/runs/rel_early/watch_effects"
printf 'rel_early\n' > "$FAKE_GH_DIR/next_dispatch"
if ! watch_release_workflow 572 > "$tmp/out" 2>&1; then
  cat "$tmp/out" >&2
  fail "stable release early watch return should wait for completion"
fi
[[ ! -f "$FAKE_GH_DIR/conclusion_while_running" ]] || fail "must not read stable release conclusion before completed"
grep -q 'run watch rel_early' "$FAKE_GH_DIR/calls.log" || fail "expected watch for stable release"

echo "ok"

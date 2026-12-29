#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
export GITHUB_REPOSITORY="example/sonar"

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

if [[ "${1:-} ${2:-}" == "run list" ]]; then
  shift 2
  sha=""
  limit=20
  jqexpr=""
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --commit) sha="$2"; shift 2 ;;
      --limit) limit="$2"; shift 2 ;;
      --jq) jqexpr="$2"; shift 2 ;;
      --repo|--workflow|--branch|--event|--json|--status) shift 2 ;;
      *) shift ;;
    esac
  done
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
  read -r sha status conclusion url < "$meta"
  case "$jsonfield" in
    status) echo "$status" ;;
    conclusion) echo "$conclusion" ;;
    url) echo "$url" ;;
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

echo "unexpected gh call: $*" >&2
exit 1
FAKE_GH
chmod +x "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH"

# shellcheck source=/dev/null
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
}

create_run() {
  local id="$1" sha="$2" status="$3" conclusion="$4" url="${5:-https://example.test/runs/$1}"
  mkdir -p "$FAKE_GH_DIR/runs/$id"
  printf '%s %s %s %s\n' "$sha" "$status" "$conclusion" "$url" > "$FAKE_GH_DIR/runs/$id/meta"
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

# --- transient failure is retried and mirrored ---------------------------

reset_state
new_run r1 "$SHA" completed failure
add_job r1 "e2e / e2e-macos" cancelled
add_passing_jobs r1
create_run r2 "$SHA" completed success
add_passing_jobs r2
printf 'r2\n' > "$FAKE_GH_DIR/next_dispatch"
if ! verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  cat "$tmp/out" >&2
  fail "transient failure should retry and succeed"
fi
grep -q "workflow run release-gate.yml" "$FAKE_GH_DIR/calls.log" || fail "expected a retry dispatch"
grep -q "success release-gate" "$FAKE_GH_DIR/statuses.log" || fail "expected release-gate success status mirrored"
grep -q "success test-and-build" "$FAKE_GH_DIR/statuses.log" || fail "expected job success status mirrored"
[[ ! -s "$FAKE_GH_DIR/comments.log" ]] || fail "passing retry should not comment a failure"
[[ "$(head -n 1 "$FAKE_GH_DIR/active")" == "r2" ]] || fail "retry run should be the latest active run"

# --- real failure is not retried -----------------------------------------

reset_state
new_run r1 "$SHA" completed failure
add_job r1 "e2e / e2e-macos" cancelled
add_job r1 "unit-tests / windows-unit-tests" failure
add_job r1 "unit-tests / pr-gate" failure
if verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  fail "real failure should block the release"
fi
if grep -q "workflow run release-gate.yml" "$FAKE_GH_DIR/calls.log"; then
  fail "real failure must not dispatch a retry"
fi
grep -q "18:00 自动发版已阻断" "$FAKE_GH_DIR/comments.log" || fail "expected failure comment"
grep -q "failure release-gate" "$FAKE_GH_DIR/statuses.log" || fail "expected failure status mirrored"

# --- retry cap per SHA ----------------------------------------------------

reset_state
for id in r1 r2 r3; do
  new_run "$id" "$SHA" completed failure
  add_job "$id" "e2e / e2e-macos" cancelled
done
if verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  fail "max attempts should block the release"
fi
if grep -q "workflow run release-gate.yml" "$FAKE_GH_DIR/calls.log"; then
  fail "must not retry after reaching max attempts"
fi

# --- only one retry per schedule run --------------------------------------

reset_state
new_run r1 "$SHA" completed failure
add_job r1 "e2e / e2e-macos" cancelled
create_run r2 "$SHA" completed failure
add_job r2 "e2e / e2e-macos" cancelled
printf 'r2\n' > "$FAKE_GH_DIR/next_dispatch"
if verify_release_gate_passed "$SHA" 366 292 > "$tmp/out" 2>&1; then
  fail "second transient failure should block the release"
fi
retries="$(grep -c "workflow run release-gate.yml" "$FAKE_GH_DIR/calls.log" || true)"
[[ "$retries" == "1" ]] || fail "expected exactly one retry per schedule run, got $retries"
grep -q "已自动重试：1 次（共 2 次尝试）" "$FAKE_GH_DIR/comments.log" || fail "expected retry note in failure comment"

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

# --- release-gate-status.sh mirrors verdicts ------------------------------

reset_state
new_run r1 "$SHA" completed success
add_passing_jobs r1
"$ROOT/packaging/release-gate-status.sh" r1 "$SHA" >/dev/null || fail "passing status mirror should exit 0"
[[ "$(grep -c '^success ' "$FAKE_GH_DIR/statuses.log")" == "5" ]]   || fail "expected 5 success statuses, got: $(cat "$FAKE_GH_DIR/statuses.log")"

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

echo "ok"

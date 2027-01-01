#!/usr/bin/env bash
# Shared transient-failure detection and incremental `gh run rerun --failed`
# retry helpers for Release Gate (release-pr.sh / release-schedule.sh) and
# stable Release (release-schedule.sh).

# A transient failure is one where no real test/build/publish job failed: at
# least one job was cancelled/abandoned/timed out (or failed with 0 executed
# steps due to hosted runner startup/acquisition failure). Aggregate mirror jobs
# (pr-gate, notify-failure) only reflect upstream cancelled jobs, so ignore
# them here.
workflow_run_failure_is_transient() {
  local run_id="$1" jobs name conclusion step_count transient=0
  jobs="$(gh run view "$run_id" --repo "$REPO" --json jobs --jq '.jobs[] | [.name, (.conclusion // "none"), ((.steps // []) | length)] | @tsv')" || return 1
  while IFS=$'\t' read -r name conclusion step_count; do
    [[ -n "$name" ]] || continue
    case "${name##* / }" in
      pr-gate|notify-failure) continue ;;
    esac
    case "$conclusion" in
      cancelled|abandoned|stale|startup_failure|timed_out)
        transient=1
        ;;
      failure)
        if [[ "${step_count:-}" == "0" ]]; then
          transient=1
        else
          return 1
        fi
        ;;
    esac
  done <<< "$jobs"
  [[ "$transient" -eq 1 ]]
}

workflow_run_attempt_count() {
  local run_id="$1" attempt
  attempt="$(gh run view "$run_id" --repo "$REPO" --json attempt --jq '.attempt // 1' 2>/dev/null || echo 1)"
  if [[ "$attempt" =~ ^[0-9]+$ && "$attempt" -ge 1 ]]; then
    printf '%s\n' "$attempt"
  else
    printf '1\n'
  fi
}

# Wait until GitHub reports the workflow run as completed. `gh run watch` can
# return early on transient API errors, so callers must not read an empty
# conclusion and misclassify a still-running workflow as failed.
wait_for_workflow_run_completed() {
  local run_id="$1"
  local max_watch_attempts="${WORKFLOW_WATCH_MAX_ATTEMPTS:-5}"
  local retry_delay="${WORKFLOW_WATCH_RETRY_DELAY:-10}"
  local status="" attempt=1

  while [[ "$attempt" -le "$max_watch_attempts" ]]; do
    status="$(gh run view "$run_id" --repo "$REPO" --json status --jq '.status // ""' 2>/dev/null || true)"
    if [[ "$status" == "completed" ]]; then
      return 0
    fi
    echo "Waiting for workflow run $run_id to complete (status: ${status:-unknown})..."
    gh run watch "$run_id" --repo "$REPO" --exit-status || true
    status="$(gh run view "$run_id" --repo "$REPO" --json status --jq '.status // ""' 2>/dev/null || true)"
    if [[ "$status" == "completed" ]]; then
      return 0
    fi
    if [[ "$attempt" -lt "$max_watch_attempts" && "$retry_delay" -gt 0 ]]; then
      sleep "$retry_delay"
    fi
    attempt=$((attempt + 1))
  done

  echo "Workflow run $run_id did not reach completed status after ${max_watch_attempts} watch attempts (last status: ${status:-unknown})." >&2
  return 1
}

# Re-run only failed/cancelled jobs in an existing workflow run so already
# passing platform jobs do not waste runners or re-queue on macOS. Waits for
# the run attempt to advance (or leave completed state) so `gh run watch` does
# not immediately observe the previous attempt's completion.
rerun_failed_workflow_run() {
  local run_id="$1"
  local backoff="${RETRY_BACKOFF_SECONDS:-30}"
  local poll_attempts="${RETRY_POLL_ATTEMPTS:-30}"
  local poll_interval="${RETRY_POLL_INTERVAL:-5}"
  local prev_attempt cur_attempt cur_status

  prev_attempt="$(workflow_run_attempt_count "$run_id")"
  if [[ "$backoff" -gt 0 ]]; then
    sleep "$backoff"
  fi
  if ! gh run rerun "$run_id" --failed --repo "$REPO" >/dev/null 2>&1; then
    return 1
  fi
  for _ in $(seq 1 "$poll_attempts"); do
    cur_attempt="$(workflow_run_attempt_count "$run_id")"
    cur_status="$(gh run view "$run_id" --repo "$REPO" --json status --jq '.status // ""' 2>/dev/null || true)"
    if [[ "$cur_attempt" -gt "$prev_attempt" ]] || [[ -n "$cur_status" && "$cur_status" != "completed" ]]; then
      return 0
    fi
    if [[ "$poll_interval" -gt 0 ]]; then
      sleep "$poll_interval"
    fi
  done
  return 1
}

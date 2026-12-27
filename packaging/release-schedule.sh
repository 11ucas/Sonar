#!/usr/bin/env bash
# Publish the stable release at 18:00 Asia/Shanghai when a batch is waiting and
# Release Gate (full unit tests + multi-system core E2E + Pre-version) is ALL PASS.
# No release pull request and no unpublished changelog commit: do nothing.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
REPO="${GITHUB_REPOSITORY:?}"
MAX_RELEASE_GATE_ATTEMPTS="${MAX_RELEASE_GATE_ATTEMPTS:-3}"

latest_stable_tag() {
  git tag -l 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n 1 || true
}

release_pr_running() {
  gh run list --repo "$REPO" --workflow release-pr.yml --limit 20 --json status \
    --jq '[.[] | select(.status == "queued" or .status == "in_progress" or .status == "pending" or .status == "waiting" or .status == "requested")] | length'
}

wait_until_release_pr_idle() {
  local running
  for _ in $(seq 1 80); do
    running="$(release_pr_running)"
    if [[ "$running" == "0" ]]; then
      return 0
    fi
    echo "release-pr workflow is still running."
    sleep 15
  done
  echo "release-pr workflow did not finish." >&2
  return 1
}

open_release_pr() {
  gh pr list --repo "$REPO" --head release/next --base main --state open --json number --jq '.[0].number // empty'
}

open_release_issue() {
  gh issue list --repo "$REPO" --label release --state open --limit 1 --json number --jq '.[0].number // empty' 2>/dev/null || true
}

comment_release_issue() {
  local issue_num="$1" body="$2"
  [[ -n "$issue_num" ]] || return 0
  gh issue comment "$issue_num" --repo "$REPO" --body "$body" >/dev/null || true
}

latest_gate_run_id() {
  local sha="$1"
  gh run list --repo "$REPO" --workflow release-gate.yml --branch release/next --commit "$sha" --limit 1 --json databaseId --jq '.[0].databaseId // empty'
}

gate_run_count() {
  local sha="$1"
  gh run list --repo "$REPO" --workflow release-gate.yml --branch release/next --commit "$sha" --limit 20 --json databaseId --jq 'length'
}

dispatch_release_gate() {
  local sha="$1" pr_num="$2" issue_num="$3" previous_run_id="${4:-}" run_id=""
  gh workflow run release-gate.yml --repo "$REPO" --ref release/next \
    -f release_issue="$issue_num" \
    -f pr_number="$pr_num" >/dev/null
  for _ in $(seq 1 30); do
    run_id="$(latest_gate_run_id "$sha")"
    if [[ -n "$run_id" && "$run_id" != "$previous_run_id" ]]; then
      printf '%s\n' "$run_id"
      return 0
    fi
    sleep 5
  done
  return 1
}

# A transient failure is one where no real test/build job failed: jobs were
# cancelled or never started (for example GitHub could not acquire a hosted
# macOS runner). pr-gate is an aggregate check that mirrors cancelled jobs, so
# ignore it here.
release_gate_failure_is_transient() {
  local run_id="$1" jobs name conclusion transient=0
  jobs="$(gh run view "$run_id" --repo "$REPO" --json jobs --jq '.jobs[] | [.name, (.conclusion // "none")] | @tsv')" || return 1
  while IFS=$'\t' read -r name conclusion; do
    [[ -n "$name" ]] || continue
    case "${name##* / }" in
      pr-gate) continue ;;
    esac
    case "$conclusion" in
      cancelled|abandoned|stale|startup_failure|timed_out)
        transient=1
        ;;
      failure)
        return 1
        ;;
    esac
  done <<< "$jobs"
  [[ "$transient" -eq 1 ]]
}

verify_release_gate_passed() {
  local sha="$1" pr_num="$2" issue_num="$3"
  local run_id status conclusion url attempts retried=0 previous_run_id retry_note

  run_id="$(latest_gate_run_id "$sha")"
  if [[ -z "$run_id" ]]; then
    echo "No Release Gate run found for $sha; dispatching one now."
    if ! run_id="$(dispatch_release_gate "$sha" "$pr_num" "$issue_num")"; then
      comment_release_issue "$issue_num" "❌ 18:00 自动发版已阻断：无法启动 Release Gate（\`${sha:0:7}\`）。"
      echo "Release Gate run for $sha did not start." >&2
      return 1
    fi
  fi

  while :; do
    status="$(gh run view "$run_id" --repo "$REPO" --json status --jq '.status')"
    if [[ "$status" != "completed" ]]; then
      echo "Waiting for Release Gate run $run_id to complete..."
      gh run watch "$run_id" --repo "$REPO" --exit-status || true
    fi

    conclusion="$(gh run view "$run_id" --repo "$REPO" --json conclusion --jq '.conclusion // "failure"')"
    url="$(gh run view "$run_id" --repo "$REPO" --json url --jq '.url')"
    if [[ "$conclusion" == "success" ]]; then
      if ! "$ROOT/packaging/release-gate-status.sh" "$run_id" "$sha" >/dev/null; then
        echo "Could not mirror Release Gate statuses for $sha." >&2
        return 1
      fi
      echo "Release Gate run $run_id passed ($url)"
      return 0
    fi

    attempts="$(gate_run_count "$sha" 2>/dev/null || echo 0)"
    if [[ "$retried" -eq 0 && "$attempts" -lt "$MAX_RELEASE_GATE_ATTEMPTS" ]] && release_gate_failure_is_transient "$run_id"; then
      echo "Release Gate run $run_id failed transiently (attempt $attempts/$MAX_RELEASE_GATE_ATTEMPTS); retrying..."
      previous_run_id="$run_id"
      if run_id="$(dispatch_release_gate "$sha" "$pr_num" "$issue_num" "$previous_run_id")"; then
        retried=1
        continue
      fi
      echo "Could not start a retry for Release Gate run $previous_run_id." >&2
      run_id="$previous_run_id"
      conclusion="$(gh run view "$run_id" --repo "$REPO" --json conclusion --jq '.conclusion // "failure"')"
      url="$(gh run view "$run_id" --repo "$REPO" --json url --jq '.url')"
    fi
    break
  done

  "$ROOT/packaging/release-gate-status.sh" "$run_id" "$sha" >/dev/null || true
  echo "Release Gate run $run_id concluded with: $conclusion ($url)" >&2
  retry_note=""
  if [[ "$retried" -eq 1 ]]; then
    retry_note="
- 已自动重试：1 次（共 ${attempts} 次尝试）"
  fi
  comment_release_issue "$issue_num" "❌ 18:00 自动发版已阻断：Release Gate（全量单测 + 多系统核心 E2E + Pre-version）未通过（结论：\`${conclusion}\`）。

- 流水线：[查看失败日志](${url})
- 提交：\`${sha:0:7}\`${retry_note}

请修复并合入 \`main\` 后等待自动重跑，或处理完成后手动重试。"
  return 1
}

# Merge release/next once Release Gate and main's required checks ALL PASS. Nothing open is success.
merge_release_pr() {
  local number issue_num state ready running sha merge_sha
  number="$(open_release_pr)" || return 1
  if [[ -z "$number" ]]; then
    echo "No open release pull request."
    return 0
  fi
  wait_until_release_pr_idle || return 1
  number="$(open_release_pr)" || return 1
  if [[ -z "$number" ]]; then
    echo "Release pull request closed while waiting."
    return 0
  fi

  issue_num="$(open_release_issue)"
  sha="$(gh pr view "$number" --repo "$REPO" --json headRefOid --jq '.headRefOid')" || return 1

  verify_release_gate_passed "$sha" "$number" "$issue_num" || return 1

  ready=0
  for _ in $(seq 1 40); do
    state="$(gh pr view "$number" --repo "$REPO" --json mergeStateStatus,mergeable --jq '.mergeStateStatus + " " + .mergeable')" || return 1
    echo "release PR #$number is $state"
    case "$state" in
      CLEAN\ MERGEABLE)
        ready=1
        break
        ;;
      DIRTY\ *)
        echo "Release PR #$number has conflicts." >&2
        comment_release_issue "$issue_num" "❌ 18:00 自动发版已阻断：Release PR #${number} 存在合并冲突。"
        return 1
        ;;
      BLOCKED\ *|UNSTABLE\ *)
        echo "Release PR #$number is $state; waiting briefly for status propagation..."
        ;;
    esac
    sleep 15
  done
  if [[ "$ready" != "1" ]]; then
    echo "Release PR #$number did not become CLEAN MERGEABLE." >&2
    comment_release_issue "$issue_num" "❌ 18:00 自动发版已阻断：Release PR #${number} 状态为 \`${state}\`，未满足 ALL PASS 准出条件。"
    return 1
  fi

  running="$(release_pr_running)" || return 1
  if [[ "$running" != "0" ]]; then
    echo "release-pr started again."
    return 2
  fi

  if ! gh pr merge "$number" --repo "$REPO" --squash --match-head-commit "$sha"; then
    echo "Merge was rejected." >&2
    return 2
  fi

  merge_sha="$(gh pr view "$number" --repo "$REPO" --json mergeCommit --jq '.mergeCommit.oid')" || return 1
  for _ in $(seq 1 20); do
    git fetch origin main --quiet || return 1
    if [[ "$(git rev-parse origin/main)" == "$merge_sha" ]]; then
      echo "Merged release PR #$number as $merge_sha"
      return 0
    fi
    sleep 3
  done
  echo "main did not move to $merge_sha" >&2
  return 1
}

# 0 when origin/main is an unpublished changelog commit with pending notes.
publish_needed() {
  local sha="$1" base pending_status
  if ! git rev-parse --verify "${sha}^{commit}" >/dev/null 2>&1; then
    echo "main has no parent commit."
    return 1
  fi
  if ! git diff --name-only "${sha}^" "$sha" | grep -qx 'CHANGELOG.md'; then
    echo "main has no changelog update."
    return 1
  fi
  if git tag --points-at "$sha" | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
    echo "main is already tagged."
    return 1
  fi
  base="$(latest_stable_tag)"
  pending_status=0
  ./packaging/changesets.sh pending --base "$base" --head "$sha" --repo "$REPO" >/dev/null || pending_status=$?
  if [[ "$pending_status" -eq 2 ]]; then
    echo "No unreleased changesets."
    return 1
  fi
  if [[ "$pending_status" -ne 0 ]]; then
    echo "Could not read pending changesets." >&2
    exit "$pending_status"
  fi
  return 0
}

dispatch_release() {
  local issue_num="$1" before run_id tag release_url
  before="$(gh run list --repo "$REPO" --workflow release.yml --branch main --event workflow_dispatch --limit 1 --json databaseId --jq '.[0].databaseId // 0')" || exit 1
  gh workflow run release.yml --repo "$REPO" --ref main || exit 1
  run_id=""
  for _ in $(seq 1 30); do
    run_id="$(gh run list --repo "$REPO" --workflow release.yml --branch main --event workflow_dispatch --limit 1 --json databaseId --jq '.[0].databaseId // empty')"
    if [[ -n "$run_id" && "$run_id" != "$before" ]]; then
      break
    fi
    run_id=""
    sleep 5
  done
  if [[ -z "$run_id" ]]; then
    comment_release_issue "$issue_num" "❌ 正式版发布失败：未检测到 \`release.yml\` 启动。"
    echo "Release workflow did not start." >&2
    exit 1
  fi
  echo "Watching release run $run_id"
  if ! gh run watch "$run_id" --repo "$REPO" --exit-status; then
    local url
    url="$(gh run view "$run_id" --repo "$REPO" --json url --jq '.url')"
    comment_release_issue "$issue_num" "❌ 正式版发布流水线失败：[查看日志](${url})"
    exit 1
  fi
  git fetch origin main --tags --force --quiet || exit 1
  tag="$(git tag --points-at origin/main | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n 1 || true)"
  if [[ -z "$tag" ]]; then
    comment_release_issue "$issue_num" "❌ 正式版发布流水线已结束，但未在 \`main\` 上生成正式 Tag。"
    echo "Release workflow finished without a stable tag." >&2
    exit 1
  fi

  release_url="https://github.com/${REPO}/releases/tag/${tag}"
  if [[ -n "$issue_num" ]]; then
    gh issue close "$issue_num" --repo "$REPO" --reason completed --comment "✅ 正式版 [\`${tag}\`](${release_url}) 已发布完成，自动关闭本次发版 Issue。" >/dev/null || true
  fi
}

main() {
  cd "$ROOT"
  git fetch origin main --tags --force --quiet

  local status=0
  for _ in $(seq 1 5); do
    merge_release_pr && status=0 || status=$?
    if [[ "$status" -eq 0 ]]; then
      break
    fi
    if [[ "$status" -ne 2 ]]; then
      exit "$status"
    fi
    echo "Release pull request moved. Retrying."
  done
  if [[ "$status" -ne 0 ]]; then
    echo "Could not merge the release pull request." >&2
    exit 1
  fi

  local sha issue_num
  sha="$(git rev-parse origin/main)"
  issue_num="$(open_release_issue)"
  if publish_needed "$sha"; then
    # This merge is done with GITHUB_TOKEN, so the push does not start release.yml.
    dispatch_release "$issue_num"
  else
    echo "Nothing to publish."
  fi
}

if [[ "${BASH_SOURCE[0]}" == "$0" ]]; then
  main "$@"
fi

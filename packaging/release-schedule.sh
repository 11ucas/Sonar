#!/usr/bin/env bash
# Publish the stable release at 18:00 Asia/Shanghai when a batch is waiting and
# Release Gate (full unit tests + multi-system core E2E + Pre-version) is ALL PASS.
# No release pull request and no unpublished changelog commit: do nothing.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
REPO="${GITHUB_REPOSITORY:?}"

git fetch origin main --tags --force --quiet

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

verify_release_gate_passed() {
  local sha="$1" pr_num="$2" issue_num="$3"
  local run_id status conclusion url

  run_id="$(gh run list --repo "$REPO" --workflow release-gate.yml --branch release/next --commit "$sha" --limit 1 --json databaseId --jq '.[0].databaseId // empty')"
  if [[ -z "$run_id" ]]; then
    echo "No Release Gate run found for $sha; dispatching one now."
    gh workflow run release-gate.yml --repo "$REPO" --ref release/next \
      -f release_issue="$issue_num" \
      -f pr_number="$pr_num"
    for _ in $(seq 1 30); do
      run_id="$(gh run list --repo "$REPO" --workflow release-gate.yml --branch release/next --commit "$sha" --limit 1 --json databaseId --jq '.[0].databaseId // empty')"
      [[ -n "$run_id" ]] && break
      sleep 5
    done
    if [[ -z "$run_id" ]]; then
      comment_release_issue "$issue_num" "❌ 18:00 自动发版已阻断：无法启动 Release Gate（\`${sha:0:7}\`）。"
      echo "Release Gate run for $sha did not start." >&2
      return 1
    fi
  fi

  status="$(gh run view "$run_id" --repo "$REPO" --json status --jq '.status')"
  if [[ "$status" != "completed" ]]; then
    echo "Waiting for Release Gate run $run_id to complete..."
    gh run watch "$run_id" --repo "$REPO" --exit-status || true
  fi

  conclusion="$(gh run view "$run_id" --repo "$REPO" --json conclusion --jq '.conclusion // "failure"')"
  url="$(gh run view "$run_id" --repo "$REPO" --json url --jq '.url')"
  if [[ "$conclusion" != "success" ]]; then
    echo "Release Gate run $run_id concluded with: $conclusion ($url)" >&2
    comment_release_issue "$issue_num" "❌ 18:00 自动发版已阻断：Release Gate（全量单测 + 多系统核心 E2E + Pre-version）未通过（结论：\`${conclusion}\`）。

- 流水线：[查看失败日志](${url})
- 提交：\`${sha:0:7}\`

请修复并合入 \`main\` 后等待自动重跑，或处理完成后手动重试。"
    return 1
  fi

  echo "Release Gate run $run_id passed ($url)"
  return 0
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

status=0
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

sha="$(git rev-parse origin/main)"
issue_num="$(open_release_issue)"
if publish_needed "$sha"; then
  # This merge is done with GITHUB_TOKEN, so the push does not start release.yml.
  dispatch_release "$issue_num"
else
  echo "Nothing to publish."
fi

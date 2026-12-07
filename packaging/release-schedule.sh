#!/usr/bin/env bash
# Publish the stable release at 18:00 Asia/Shanghai when a batch is waiting.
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

# Merge release/next once main's required checks pass. Nothing open is success.
merge_release_pr() {
  local number state ready running sha merge_sha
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

  ready=0
  for _ in $(seq 1 80); do
    state="$(gh pr view "$number" --repo "$REPO" --json mergeStateStatus,mergeable --jq '.mergeStateStatus + " " + .mergeable')" || return 1
    echo "release PR #$number is $state"
    case "$state" in
      CLEAN\ MERGEABLE|UNSTABLE\ MERGEABLE)
        ready=1
        break
        ;;
      DIRTY\ *)
        echo "Release PR #$number has conflicts." >&2
        return 1
        ;;
    esac
    sleep 30
  done
  if [[ "$ready" != "1" ]]; then
    echo "Release PR #$number did not become mergeable." >&2
    return 1
  fi

  running="$(release_pr_running)" || return 1
  if [[ "$running" != "0" ]]; then
    echo "release-pr started again."
    return 2
  fi

  sha="$(gh pr view "$number" --repo "$REPO" --json headRefOid --jq '.headRefOid')" || return 1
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
  local before run_id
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
    echo "Release workflow did not start." >&2
    exit 1
  fi
  echo "Watching release run $run_id"
  gh run watch "$run_id" --repo "$REPO" --exit-status || exit 1
  git fetch origin main --tags --force --quiet || exit 1
  if ! git tag --points-at origin/main | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+$'; then
    echo "Release workflow finished without a stable tag." >&2
    exit 1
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
if publish_needed "$sha"; then
  # This merge is done with GITHUB_TOKEN, so the push does not start release.yml.
  dispatch_release
else
  echo "Nothing to publish."
fi

#!/usr/bin/env bash
# Keep the release/next pull request and daily release issue aligned with main,
# then run the full Release Gate (full unit tests + multi-system core E2E + Pre-version build).
# The 18:00 Asia/Shanghai schedule merges release/next when Release Gate is ALL PASS.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"
REPO="${GITHUB_REPOSITORY:?}"
TODAY="$(TZ=Asia/Shanghai date +%F)"
MAX_RELEASE_GATE_ATTEMPTS="${MAX_RELEASE_GATE_ATTEMPTS:-4}"

# shellcheck source=packaging/release-retry.sh
source "$ROOT/packaging/release-retry.sh"

git fetch origin --tags --force --quiet

if [[ -n "${RELEASE_BEFORE:-}" && "$RELEASE_BEFORE" != "0000000000000000000000000000000000000000" ]]; then
  if git cat-file -e "${RELEASE_BEFORE}^{commit}" 2>/dev/null && git diff --name-only "$RELEASE_BEFORE" HEAD | grep -qx 'CHANGELOG.md'; then
    echo "This push updates CHANGELOG.md, so it is the release merge."
    exit 0
  fi
fi

latest_stable_tag() {
  git tag -l 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n 1 || true
}

close_release_pr_and_issue() {
  local number issue_num
  number="$(gh pr list --repo "$REPO" --head release/next --base main --state open --json number --jq '.[0].number // empty')"
  if [[ -n "$number" ]]; then
    gh pr close "$number" --repo "$REPO" --comment "没有待发布的变更，先关掉。有新的 changeset 合进 main 后会重新打开。"
  fi
  issue_num="$(gh issue list --repo "$REPO" --label release --state open --limit 1 --json number --jq '.[0].number // empty' || true)"
  if [[ -n "$issue_num" ]]; then
    gh issue close "$issue_num" --repo "$REPO" --reason "not planned" --comment "当前没有待发布的变更，自动关闭本次发版 Issue。"
  fi
  git push origin --delete release/next >/dev/null 2>&1 || true
}

ensure_release_issue() {
  local version="$1" pr_num="$2" sha="$3" notes="$4"
  local existing title body_file url number
  gh label create release --repo "$REPO" --color 1d76db --description "每日发版追踪" --force >/dev/null 2>&1 || true

  title="每日发版 v${version} (${TODAY})"
  body_file="$(mktemp)"
  {
    printf '## 发版概览\n\n'
    printf -- '- 目标版本：`v%s`\n' "$version"
    printf -- '- Release PR：#%s（`release/next` @ `%s`）\n' "$pr_num" "${sha:0:7}"
    printf -- '- 自动发版窗口：上海时间每日 `18:00`（全部门禁 ALL PASS 后自动合入并发布正式版）\n\n'
    printf '## 发版门禁清单\n\n'
    printf -- '- [ ] 全量单元测试回归（Linux / macOS / Windows / Android / Connectivity / Website）\n'
    printf -- '- [ ] 多系统核心端到端测试全量回归（Linux / macOS / Windows / Android）\n'
    printf -- '- [ ] 构建并发布 Pre-version 预发包（macOS / Linux / Windows / Android）\n'
    printf -- '- [ ] 18:00 自动合入 `release/next` 并发布正式版 `v%s`\n\n' "$version"
    printf '## 本次发版更新\n\n'
    printf '%s\n' "$notes"
  } > "$body_file"

  existing="$(gh issue list --repo "$REPO" --label release --state open --limit 1 --json number --jq '.[0].number // empty' || true)"
  if [[ -n "$existing" ]]; then
    gh issue edit "$existing" --repo "$REPO" --title "$title" --body-file "$body_file" >/dev/null
    number="$existing"
  else
    url="$(gh issue create --repo "$REPO" --label release --title "$title" --body-file "$body_file")"
    number="${url##*/}"
  fi
  rm -f "$body_file"
  printf '%s\n' "$number"
}

BASE="$(latest_stable_tag)"
PENDING_STATUS=0
NOTES="$(./packaging/changesets.sh pending --base "$BASE" --head HEAD --repo "$REPO")" || PENDING_STATUS=$?
if [[ "$PENDING_STATUS" -eq 2 ]]; then
  close_release_pr_and_issue
  echo "No unreleased changesets."
  exit 0
fi
[[ "$PENDING_STATUS" -eq 0 ]]

VERSION="$(./packaging/next-version.sh main)"
WORKDIR="$(mktemp -d)"
rmdir "$WORKDIR"
cleanup() {
  git worktree remove --force "$WORKDIR" >/dev/null 2>&1 || true
  rm -rf "$WORKDIR"
}
trap cleanup EXIT

MAIN_SHA="$(git rev-parse HEAD)"
git worktree add --detach "$WORKDIR" "$MAIN_SHA" >/dev/null
./packaging/changesets.sh changelog --base "$BASE" --head "$MAIN_SHA" --version "$VERSION" --repo "$REPO" > "$WORKDIR/CHANGELOG.md"
git -C "$WORKDIR" checkout -B release/next >/dev/null
git -C "$WORKDIR" add CHANGELOG.md
if git -C "$WORKDIR" diff --cached --quiet; then
  echo "CHANGELOG.md already matches main."
  exit 0
fi

git -C "$WORKDIR" -c user.name="github-actions[bot]" -c user.email="41898282+github-actions[bot]@users.noreply.github.com" commit -m "Release v${VERSION}" >/dev/null
git -C "$WORKDIR" push --force origin HEAD:release/next
SHA="$(git -C "$WORKDIR" rev-parse HEAD)"

EXISTING="$(gh pr list --repo "$REPO" --head release/next --base main --state open --json number --jq '.[0].number // empty')"
BODY_FILE="$(mktemp)"
{
  printf '合并这个 PR 会发布 **v%s**。\n\n' "$VERSION"
  printf '%s\n\n' "之后合进 main 的变更会自动写进这个 PR。Release Gate（全量单测 + 多系统核心 E2E + Pre-version 预发包）全部通过后，上海时间每日 18:00 会自动合并并发布正式版。"
  printf '## 更新\n\n'
  printf '%s\n' "$NOTES"
} > "$BODY_FILE"

if [[ -n "$EXISTING" ]]; then
  PR_NUMBER="$EXISTING"
  gh pr edit "$PR_NUMBER" --repo "$REPO" --title "Release v${VERSION}" --body-file "$BODY_FILE" >/dev/null
  echo "Updated PR #$PR_NUMBER"
else
  PR_URL="$(gh pr create --repo "$REPO" --base main --head release/next --title "Release v${VERSION}" --body-file "$BODY_FILE")"
  PR_NUMBER="${PR_URL##*/}"
  echo "Created PR #$PR_NUMBER"
fi

RELEASE_ISSUE="$(ensure_release_issue "$VERSION" "$PR_NUMBER" "$SHA" "$NOTES")"
echo "Synced daily release issue #$RELEASE_ISSUE"

# Link the daily release issue in the Release PR body (without Closes # so it closes only after stable release succeeds).
{
  printf '合并这个 PR 会发布 **v%s**。\n\n' "$VERSION"
  printf -- '- 每日发版 Issue：#%s\n' "$RELEASE_ISSUE"
  printf -- '- 准出条件：Release Gate（全量单测 + 多系统核心 E2E + Pre-version 预发包）全部 PASS\n\n'
  printf '## 更新\n\n'
  printf '%s\n' "$NOTES"
} > "$BODY_FILE"
gh pr edit "$PR_NUMBER" --repo "$REPO" --body-file "$BODY_FILE" >/dev/null
rm -f "$BODY_FILE"

# The push above uses GITHUB_TOKEN, which does not start push workflows.
# Dispatch release-gate.yml on release/next, retry transient runner failures
# incrementally with `gh run rerun --failed`, and mirror the final statuses.
dispatch_gate_for_pr() {
  local previous_run_id="${1:-}" new_id=""
  gh workflow run release-gate.yml --repo "$REPO" --ref release/next \
    -f release_issue="$RELEASE_ISSUE" \
    -f pr_number="$PR_NUMBER" >/dev/null
  for _ in $(seq 1 30); do
    new_id="$(gh run list --repo "$REPO" --workflow release-gate.yml --branch release/next --commit "$SHA" --event workflow_dispatch --limit 1 --json databaseId --jq '.[0].databaseId // empty')"
    if [[ -n "$new_id" && "$new_id" != "$previous_run_id" ]]; then
      printf '%s\n' "$new_id"
      return 0
    fi
    sleep 5
  done
  return 1
}

if ! run_id="$(dispatch_gate_for_pr)"; then
  echo "Release Gate run for $SHA did not start." >&2
  exit 1
fi

for context in test-and-build connectivity macos-native-tags pr-gate release-gate; do
  gh api --method POST "repos/$REPO/statuses/$SHA" \
    -f state=pending \
    -f context="$context" \
    -f description="Release Gate running" >/dev/null
done

dispatches=1
while :; do
  if ! wait_for_workflow_run_completed "$run_id"; then
    echo "Could not confirm completion of Release Gate run $run_id." >&2
    exit 1
  fi
  conclusion="$(gh run view "$run_id" --repo "$REPO" --json conclusion --jq '.conclusion // "failure"')"
  if [[ "$conclusion" == "success" ]]; then
    break
  fi

  remote_sha="$(git ls-remote origin refs/heads/release/next 2>/dev/null | awk '{print $1}' || true)"
  if [[ -n "$remote_sha" && "$remote_sha" != "$SHA" ]]; then
    echo "release/next moved to ${remote_sha:0:7}; stopping superseded Release Gate watcher for ${SHA:0:7}."
    exit 0
  fi

  attempt="$(workflow_run_attempt_count "$run_id")"
  total_attempts=$((dispatches - 1 + attempt))
  if [[ "$total_attempts" -lt "$MAX_RELEASE_GATE_ATTEMPTS" ]] && workflow_run_failure_is_transient "$run_id"; then
    echo "Release Gate run $run_id failed transiently (attempt $total_attempts/$MAX_RELEASE_GATE_ATTEMPTS); re-running failed jobs..."
    if rerun_failed_workflow_run "$run_id"; then
      continue
    fi
    echo "Could not rerun failed jobs for $run_id; dispatching a fresh Release Gate run..."
    if next_run_id="$(dispatch_gate_for_pr "$run_id")"; then
      run_id="$next_run_id"
      dispatches=$((dispatches + 1))
      continue
    fi
  fi
  break
done

if ! "$ROOT/packaging/release-gate-status.sh" "$run_id" "$SHA"; then
  exit 1
fi

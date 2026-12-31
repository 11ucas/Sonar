#!/usr/bin/env bash
# Report a Release Gate failure on the daily release issue unless release/next
# has already advanced to a newer commit.
set -euo pipefail

REPO="${GITHUB_REPOSITORY:?}"
ISSUE="${RELEASE_ISSUE:?}"
TRIGGERED_SHA="${TRIGGERED_SHA:?}"
COMMIT_SHORT="${COMMIT_SHORT:-${TRIGGERED_SHA:0:7}}"
RUN_URL="${RUN_URL:?}"
UNIT_TESTS_RESULT="${UNIT_TESTS_RESULT:-unknown}"
E2E_RESULT="${E2E_RESULT:-unknown}"
PREVERSION_RESULT="${PREVERSION_RESULT:-unknown}"

if [[ "${#COMMIT_SHORT}" -gt 7 ]]; then
  COMMIT_SHORT="${COMMIT_SHORT:0:7}"
fi

current_sha="$(gh api "repos/${REPO}/git/ref/heads/release/next" --jq '.object.sha // empty' 2>/dev/null || true)"
if [[ -n "$current_sha" && "$current_sha" != "$TRIGGERED_SHA" ]]; then
  echo "Release Gate run for ${TRIGGERED_SHA:0:7} was superseded by release/next @ ${current_sha:0:7}; skipping stale failure comment."
  exit 0
fi

gh issue comment "$ISSUE" --repo "$REPO" --body "❌ **Release Gate 未通过，已阻断本次发版合入**

- 提交：\`release/next\` @ \`${COMMIT_SHORT}\`
- 全量单元测试：\`${UNIT_TESTS_RESULT}\`
- 多系统核心 E2E：\`${E2E_RESULT}\`
- Pre-version 构建：\`${PREVERSION_RESULT}\`
- 流水线日志：[查看详情](${RUN_URL})

请修复问题并合入 \`main\`，系统将自动更新 \`release/next\` 并重跑发版门禁。"

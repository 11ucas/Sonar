#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$ROOT/packaging/changesets.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

expect_fail() {
  local desc="$1"
  shift
  if "$@"; then
    fail "$desc (expected failure)"
  fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

git -C "$tmp" init -q -b main
git -C "$tmp" config user.email "test@example.com"
git -C "$tmp" config user.name "test"
echo readme > "$tmp/README.md"
git -C "$tmp" add README.md
git -C "$tmp" commit -qm init
base="$(git -C "$tmp" rev-parse HEAD)"

expect_fail "bad branch" \
  env SONAR_ROOT="$tmp" "$SCRIPT" check --base "$base" --head HEAD --branch feat/no-date

mkdir -p "$tmp/.changesets"
cat > "$tmp/.changesets/dev-workflow.md" <<'EOF'
---
issue: 4
---
用 Issue 和变更说明串起开发和发版。

推送后自动开 PR。
EOF
git -C "$tmp" add .changesets/dev-workflow.md
git -C "$tmp" commit -qm "add changeset"
head_sha="$(git -C "$tmp" rev-parse HEAD)"

SONAR_ROOT="$tmp" "$SCRIPT" check --base "$base" --head "$head_sha" --branch feat/dev-workflow-2026-12-05 >/dev/null

title="$(SONAR_ROOT="$tmp" "$SCRIPT" pr-title --base "$base" --head "$head_sha" --branch feat/dev-workflow-2026-12-05)"
[[ "$title" == "用 Issue 和变更说明串起开发和发版。" ]] || fail "title was: $title"

body="$(SONAR_ROOT="$tmp" "$SCRIPT" pr-body --base "$base" --head "$head_sha" --branch feat/dev-workflow-2026-12-05)"
[[ "$body" == *"Closes #4"* ]] || fail "pr body missing Closes"
[[ "$body" == *"推送后自动开 PR。"* ]] || fail "pr body missing detail"
[[ "$body" == *"## 多系统验证"* ]] || fail "pr body missing multi-system section"
[[ "$body" == *"未提交报告"* ]] || fail "pr body should flag missing report"
[[ "$body" == *"docs/test-reports/issue-4/report.md"* ]] || fail "pr body missing report path"

verification="$(SONAR_ROOT="$tmp" "$SCRIPT" verification --base "$base" --head "$head_sha" --branch feat/dev-workflow-2026-12-05 --repo 11ucas/Sonar)"
[[ "$verification" == *"未提交报告"* ]] || fail "verification should flag missing report"
[[ "$verification" == *"docs/test-reports/issue-4/report.md"* ]] || fail "verification missing report path"

issue_report="$(SONAR_ROOT="$tmp" "$SCRIPT" issue-report --base "$base" --head "$head_sha" --branch feat/dev-workflow-2026-12-05 --repo 11ucas/Sonar)"
[[ "$issue_report" == *"## 多系统验证"* ]] || fail "issue-report missing missing-report section"
[[ "$issue_report" == *"未提交报告"* ]] || fail "issue-report should flag missing report"

mkdir -p "$tmp/docs/test-reports/issue-4"
cat > "$tmp/docs/test-reports/issue-4/report.md" <<'EOF'
# 多系统验证报告

- 结论：通过

通过全部用例。

| 编号 | 结果 | 证据 |
| --- | --- | --- |
| TC-01 | 通过 | [截图](screenshots/windows/TC-01.png) |
EOF
git -C "$tmp" add docs/test-reports/issue-4/report.md
git -C "$tmp" commit -qm "add multi-system report"
report_sha="$(git -C "$tmp" rev-parse HEAD)"
body="$(SONAR_ROOT="$tmp" "$SCRIPT" pr-body --base "$base" --head "$report_sha" --branch feat/dev-workflow-2026-12-05 --repo 11ucas/Sonar)"
[[ "$body" == *"结论：通过"* ]] || fail "pr body missing report conclusion"
[[ "$body" == *"https://github.com/11ucas/Sonar/blob/${report_sha}/docs/test-reports/issue-4/report.md"* ]] || fail "pr body missing report link"
[[ "$body" != *"未提交报告"* ]] || fail "pr body with report should not flag a missing report"

verification="$(SONAR_ROOT="$tmp" "$SCRIPT" verification --base "$base" --head "$report_sha" --branch feat/dev-workflow-2026-12-05 --repo 11ucas/Sonar)"
[[ "$verification" == *"结论：通过"* ]] || fail "verification missing report conclusion"
[[ "$verification" == *"https://github.com/11ucas/Sonar/blob/${report_sha}/docs/test-reports/issue-4/report.md"* ]] || fail "verification missing report link"

issue_report="$(SONAR_ROOT="$tmp" "$SCRIPT" issue-report --base "$base" --head "$report_sha" --branch feat/dev-workflow-2026-12-05 --repo 11ucas/Sonar)"
[[ "$issue_report" == *"# 多系统验证报告"* ]] || fail "issue-report missing full report"
[[ "$issue_report" == *"通过全部用例。"* ]] || fail "issue-report missing report content"
[[ "$issue_report" == *"https://github.com/11ucas/Sonar/blob/${report_sha}/docs/test-reports/issue-4/screenshots/windows/TC-01.png"* ]] || fail "issue-report did not rewrite evidence link"
[[ "$issue_report" != *"(screenshots/"* ]] || fail "issue-report kept relative evidence link"

cat > "$tmp/docs/test-reports/issue-4/report.md" <<'EOF'
# 多系统验证报告

- 结论：未经过多系统测试

开发环境没有 VMPal。
EOF
git -C "$tmp" add docs/test-reports/issue-4/report.md
git -C "$tmp" commit -qm "record skipped multi-system test"
skip_sha="$(git -C "$tmp" rev-parse HEAD)"
body="$(SONAR_ROOT="$tmp" "$SCRIPT" pr-body --base "$base" --head "$skip_sha" --branch feat/dev-workflow-2026-12-05 --repo 11ucas/Sonar)"
[[ "$body" == *"结论：未经过多系统测试"* ]] || fail "pr body missing skipped conclusion"

verification="$(SONAR_ROOT="$tmp" "$SCRIPT" verification --base "$base" --head "$skip_sha" --branch feat/dev-workflow-2026-12-05 --repo 11ucas/Sonar)"
[[ "$verification" == *"结论：未经过多系统测试"* ]] || fail "verification missing skipped conclusion"

issue_report="$(SONAR_ROOT="$tmp" "$SCRIPT" issue-report --base "$base" --head "$skip_sha" --branch feat/dev-workflow-2026-12-05 --repo 11ucas/Sonar)"
[[ "$issue_report" == *"结论：未经过多系统测试"* ]] || fail "issue-report missing skipped conclusion"
[[ "$issue_report" == *"开发环境没有 VMPal"* ]] || fail "issue-report missing skipped reason"

collected="$(SONAR_ROOT="$tmp" "$SCRIPT" collect --base "$base" --head "$head_sha" --repo 11ucas/Sonar)"
[[ "$collected" == *"https://github.com/11ucas/Sonar/issues/4"* ]] || fail "collect missing link"
[[ "$collected" == *"推送后自动开 PR。"* ]] || fail "collect missing body"

notes="$(SONAR_ROOT="$tmp" "$SCRIPT" notes --channel alpha --base "$base" --head "$head_sha" --repo 11ucas/Sonar --version 0.3.29-alpha.dev-workflow.abc --tag v0.3.29-alpha.dev-workflow.abc --sha abc --commit abcdef --branch feat/dev-workflow-2026-12-05 --pr 9)"
[[ "$notes" == *"PR #9"* ]] || fail "notes missing pr"
[[ "$notes" == *"## 更新"* ]] || fail "notes missing changelog heading"
[[ "$notes" == *"xattr -cr /Applications/Sonar.app"* ]] || fail "notes missing install"

empty="$(SONAR_ROOT="$tmp" "$SCRIPT" collect --base "$head_sha" --head "$head_sha" --repo 11ucas/Sonar)"
[[ "$empty" == *"没有新的变更说明"* ]] || fail "empty collect was: $empty"

expect_fail "nothing pending" \
  env SONAR_ROOT="$tmp" "$SCRIPT" pending --base "$head_sha" --head "$head_sha" --repo 11ucas/Sonar

cat > "$tmp/CHANGELOG.md" <<'EOF'
# 更新日志

## v0.3.0

旧说明
EOF
git -C "$tmp" add CHANGELOG.md
git -C "$tmp" commit -qm "old changelog"
clog_head="$(git -C "$tmp" rev-parse HEAD)"
clog="$(SONAR_ROOT="$tmp" "$SCRIPT" changelog --base "$base" --head "$clog_head" --version 0.3.1 --repo 11ucas/Sonar)"
[[ "$clog" == *"## v0.3.1"* ]] || fail "changelog missing new version"
[[ "$clog" == *"## v0.3.0"* ]] || fail "changelog dropped history"
[[ "$clog" == *"旧说明"* ]] || fail "changelog missing old notes"
[[ "$clog" == *"推送后自动开 PR。"* ]] || fail "changelog missing changeset"
printf '%s\n' "$clog" > "$tmp/CHANGELOG.md"
git -C "$tmp" add CHANGELOG.md
git -C "$tmp" commit -qm "rewrite changelog"
rewrite_head="$(git -C "$tmp" rev-parse HEAD)"
rewritten="$(SONAR_ROOT="$tmp" "$SCRIPT" changelog --base "$base" --head "$rewrite_head" --version 0.3.1 --repo 11ucas/Sonar)"
count="$(printf '%s\n' "$rewritten" | grep -c '## v0.3.1' || true)"
[[ "$count" -eq 1 ]] || fail "changelog duplicated the new version ($count)"

# A file that already exists on the base is not a new changeset.
expect_fail "modified existing changeset" \
  env SONAR_ROOT="$tmp" "$SCRIPT" check --base "$head_sha" --head "$head_sha" --branch feat/dev-workflow-2026-12-05

cat > "$tmp/.changesets/dev-workflow.md" <<'EOF'
---
---
没有 issue
EOF
git -C "$tmp" add .changesets/dev-workflow.md
git -C "$tmp" commit -qm "break changeset"
bad="$(git -C "$tmp" rev-parse HEAD)"
expect_fail "missing issue" \
  env SONAR_ROOT="$tmp" "$SCRIPT" check --base "$base" --head "$bad" --branch feat/dev-workflow-2026-12-05

ver="$("$ROOT/packaging/next-version.sh" alpha feat/finder-native-tags-2026-12-05 abc1234)"
[[ "$ver" == *-alpha.finder-native-tags.abc1234 ]] || fail "version slug was: $ver"
[[ "$ver" != *2026* ]] || fail "date leaked into version: $ver"

echo "ok"

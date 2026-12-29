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
integration_body="$(SONAR_ROOT="$tmp" "$SCRIPT" pr-body --base "$base" --head "$head_sha" --branch feat/dev-workflow-2026-12-05 --base-branch release/v1.0)"
[[ "$integration_body" == *"Refs #4"* ]] || fail "integration pr body missing Refs"
[[ "$integration_body" != *"Closes #4"* ]] || fail "integration pr body should not close the issue"
[[ "$body" == *"推送后自动开 PR。"* ]] || fail "pr body missing detail"
[[ "$body" == *"## 多系统验证"* ]] || fail "pr body missing multi-system section"
[[ "$body" == *"PR CI 三端自动化单测与轻量"* ]] || fail "pr body should describe default CI multi-platform verification"

verification="$(SONAR_ROOT="$tmp" "$SCRIPT" verification --base "$base" --head "$head_sha" --branch feat/dev-workflow-2026-12-05 --repo 11ucas/Sonar)"
[[ "$verification" == *"PR CI 三端自动化单测与轻量"* ]] || fail "verification should describe default CI multi-platform verification"

issue_report="$(SONAR_ROOT="$tmp" "$SCRIPT" issue-report --base "$base" --head "$head_sha" --branch feat/dev-workflow-2026-12-05 --repo 11ucas/Sonar)"
[[ "$issue_report" == *"## 多系统验证"* ]] || fail "issue-report missing multi-system section"
[[ "$issue_report" == *"PR CI 三端自动化单测与轻量"* ]] || fail "issue-report should describe default CI multi-platform verification"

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
[[ "$notes" == *"notarized by Apple"* ]] || fail "notes missing macOS signing note"
[[ "$notes" != *"xattr -cr"* ]] || fail "notes should not require the xattr workaround"
[[ "$notes" == *"Sonar-0.3.29-alpha.dev-workflow.abc-windows-amd64-setup.exe"* ]] || fail "alpha notes missing windows installer"
[[ "$notes" == *"Sonar-0.3.29-alpha.dev-workflow.abc-windows-amd64.zip"* ]] || fail "alpha notes missing windows zip"
[[ "$notes" == *"Sonar-0.3.29-alpha.dev-workflow.abc-android.apk"* ]] || fail "alpha notes missing android apk"

pre_notes="$(SONAR_ROOT="$tmp" "$SCRIPT" notes --channel preversion --base "$base" --head "$head_sha" --repo 11ucas/Sonar --version 0.3.29-rc.abc1234 --tag v0.3.29-rc.abc1234 --sha abc1234 --commit abcdef --branch release/next --pr 12)"
[[ "$pre_notes" == *"Pre-version (RC)"* ]] || fail "preversion notes missing header"
[[ "$pre_notes" == *"PR #12"* ]] || fail "preversion notes missing pr"
[[ "$pre_notes" == *"Sonar-0.3.29-rc.abc1234-windows-amd64-setup.exe"* ]] || fail "preversion notes missing windows installer"
[[ "$pre_notes" == *"Sonar-0.3.29-rc.abc1234-windows-amd64.zip"* ]] || fail "preversion notes missing windows zip"
[[ "$pre_notes" == *"Sonar-0.3.29-rc.abc1234-android.apk"* ]] || fail "preversion notes missing android apk"

main_notes="$(SONAR_ROOT="$tmp" "$SCRIPT" notes --channel main --base "$base" --head "$head_sha" --repo 11ucas/Sonar --version 0.3.29 --tag v0.3.29 --sha abc1234 --commit abcdef --branch main)"
[[ "$main_notes" == *"Sonar-0.3.29-windows-amd64-setup.exe"* ]] || fail "main notes missing windows installer"
[[ "$main_notes" == *"Sonar-0.3.29-windows-amd64.zip"* ]] || fail "main notes missing windows zip"
[[ "$main_notes" == *"Sonar-0.3.29-android.apk"* ]] || fail "main notes missing android apk"

# Verify fix/ branches are accepted identically to feat/ branches.
SONAR_ROOT="$tmp" "$SCRIPT" check --base "$base" --head "$head_sha" --branch fix/dev-workflow-2026-12-05 >/dev/null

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

# Curated release notes live in docs/releases/v<version>.md so CHANGELOG.md stays
# untouched until release/next runs Release Gate, and notes do not duplicate headings.
mkdir -p "$tmp/docs/releases"
cat > "$tmp/docs/releases/v0.3.2.md" <<'EOF'
## v0.3.2

<!-- curated v0.3.2 -->
### 升级须知

- 审校版发布说明。
EOF
git -C "$tmp" add docs/releases/v0.3.2.md
git -C "$tmp" commit -qm "add curated release notes"
curated_head="$(git -C "$tmp" rev-parse HEAD)"
curated_clog="$(SONAR_ROOT="$tmp" "$SCRIPT" changelog --base "$base" --head "$curated_head" --version 0.3.2 --repo 11ucas/Sonar)"
count_curated="$(printf '%s\n' "$curated_clog" | grep -c '^## v0.3.2$' || true)"
[[ "$count_curated" -eq 1 ]] || fail "curated changelog duplicated version heading ($count_curated)"
[[ "$curated_clog" == *"curated v0.3.2"* ]] || fail "changelog did not inject docs/releases/v0.3.2.md"
[[ "$curated_clog" == *"## v0.3.1"* ]] || fail "curated changelog dropped prior versions"
[[ "$curated_clog" == *"## v0.3.0"* ]] || fail "curated changelog dropped older history"
curated_pre="$(SONAR_ROOT="$tmp" "$SCRIPT" notes --channel preversion --base "$base" --head "$curated_head" --repo 11ucas/Sonar --version 0.3.2-rc.abc1234 --tag v0.3.2-rc.abc1234 --sha abc1234 --commit deadbeef --pr 15)"
[[ "$curated_pre" == *"curated v0.3.2"* ]] || fail "preversion notes did not use docs/releases/v0.3.2.md"
[[ "$curated_pre" != *"## v0.3.2"* ]] || fail "preversion notes duplicated version heading under ## 更新"
curated_main="$(SONAR_ROOT="$tmp" "$SCRIPT" notes --channel main --base "$base" --head "$curated_head" --repo 11ucas/Sonar --version 0.3.2 --tag v0.3.2 --sha abc1234 --commit deadbeef)"
[[ "$curated_main" == *"curated v0.3.2"* ]] || fail "main notes did not use docs/releases/v0.3.2.md"
[[ "$curated_main" != *"## v0.3.2"* ]] || fail "main notes duplicated version heading under ## 更新"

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

fix_ver="$("$ROOT/packaging/next-version.sh" alpha fix/search-crash-2026-12-17 def5678)"
[[ "$fix_ver" == *-alpha.search-crash.def5678 ]] || fail "fix version slug was: $fix_ver"

pre_ver="$("$ROOT/packaging/next-version.sh" preversion abc1234)"
[[ "$pre_ver" == *-rc.abc1234 ]] || fail "preversion was: $pre_ver"

echo "ok"

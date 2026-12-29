#!/usr/bin/env bash
# Changeset fragments are the user-facing notes for a feature branch.
# Feature branches add exactly one new file, .changesets/<slug>.md.
# Stable releases collect every fragment added since the previous stable tag.
set -euo pipefail

ROOT="${SONAR_ROOT:-$(cd "$(dirname "$0")/.." && pwd)}"

die() {
  echo "changesets: $*" >&2
  exit 1
}

branch_slug() {
  local name="${1#feat/}"
  name="${name#fix/}"
  name="${name%-[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]}"
  printf '%s\n' "$name"
}

valid_branch() {
  [[ "$1" =~ ^(feat|fix)/[a-z0-9]+(-[a-z0-9]+)*-[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]]
}

is_note() {
  local path="$1"
  [[ "$(dirname "$path")" == ".changesets" ]] || return 1
  [[ "$(basename "$path")" == *.md ]] || return 1
  [[ "$(basename "$path")" == "README.md" ]] && return 1
  return 0
}

read_changeset() {
  local file="$1" line n=0 in_front=1 issue="" body=""
  [[ -f "$file" ]] || die "missing file $file"
  while IFS= read -r line || [[ -n "$line" ]]; do
    n=$((n + 1))
    if [[ $n -eq 1 ]]; then
      [[ "$line" == "---" ]] || die "$file must start with ---"
      continue
    fi
    if [[ $in_front -eq 1 ]]; then
      if [[ "$line" == "---" ]]; then
        in_front=0
        continue
      fi
      if [[ "$line" =~ ^issue:[[:space:]]*([0-9]+)[[:space:]]*$ ]]; then
        [[ -z "$issue" ]] || die "$file sets issue more than once"
        issue="${BASH_REMATCH[1]}"
        continue
      fi
      [[ -z "$line" ]] && continue
      die "$file has unsupported frontmatter line: $line"
    fi
    body+="$line"$'\n'
  done < "$file"
  [[ $in_front -eq 0 ]] || die "$file is missing the closing ---"
  [[ -n "$issue" ]] || die "$file is missing 'issue: <number>'"
  while [[ "$body" =~ [[:space:]]$ ]]; do
    body="${body%?}"
  done
  [[ "$body" =~ [^[:space:]] ]] || die "$file needs a user-facing description"
  ISSUE="$issue"
  BODY="$body"
}

added_notes() {
  local base="$1" head="$2" status old new path
  ADDED=()
  git -C "$ROOT" rev-parse --verify --quiet "$head^{commit}" >/dev/null || die "unknown head $head"
  if [[ -z "$base" ]]; then
    while IFS= read -r path; do
      [[ -n "$path" ]] || continue
      is_note "$path" || continue
      ADDED+=("$path")
    done < <(git -C "$ROOT" ls-tree -r --name-only "$head" -- .changesets)
    return
  fi
  git -C "$ROOT" rev-parse --verify --quiet "$base^{commit}" >/dev/null || die "unknown base $base"
  while IFS=$'\t' read -r status old new; do
    [[ -n "${status:-}" ]] || continue
    case "$status" in
      A) path="$old" ;;
      R*) path="$new" ;;
      *) continue ;;
    esac
    is_note "$path" || continue
    ADDED+=("$path")
  done < <(git -C "$ROOT" diff --name-status --find-renames "$base" "$head" -- .changesets || true)
}

require_feature_note() {
  local branch="$1" slug path found=0 p
  valid_branch "$branch" || die "branch must look like feat/<slug>-YYYY-MM-DD or fix/<slug>-YYYY-MM-DD (got: $branch)"
  slug="$(branch_slug "$branch")"
  [[ "$slug" =~ ^[a-z0-9]+(-[a-z0-9]+)*$ ]] || die "branch slug is empty after removing the date"
  path=".changesets/${slug}.md"
  for p in "${ADDED[@]+"${ADDED[@]}"}"; do
    if [[ "$p" == "$path" ]]; then
      found=1
    fi
  done
  [[ "$found" -eq 1 ]] || die "add a new file $path. It must not already exist on the base branch"
  if [[ "${#ADDED[@]}" -ne 1 ]]; then
    die "a feature branch must add exactly one changeset ($path)"
  fi
  NOTE="$path"
}

notes_newest_first() {
  local head="$1" path ts
  ORDERED=()
  local lines=()
  for path in "${ADDED[@]+"${ADDED[@]}"}"; do
    ts="$(git -C "$ROOT" log -1 --format=%ct "$head" -- "$path" 2>/dev/null || true)"
    ts="${ts:-0}"
    lines+=("${ts} ${path}")
  done
  [[ "${#lines[@]}" -eq 0 ]] && return
  while read -r _ path; do
    ORDERED+=("$path")
  done < <(printf '%s\n' "${lines[@]}" | sort -nr)
}

emit_notes() {
  local repo="$1" path
  if [[ "${#ORDERED[@]}" -eq 0 ]]; then
    echo "本次发布没有新的变更说明。"
    return
  fi
  for path in "${ORDERED[@]}"; do
    read_changeset "$ROOT/$path"
    if [[ -n "$repo" ]]; then
      printf '### [#%s](https://github.com/%s/issues/%s)\n\n' "$ISSUE" "$repo" "$ISSUE"
    else
      printf '### #%s\n\n' "$ISSUE"
    fi
    printf '%s\n\n' "$BODY"
  done
}

# Previous changelog sections, without a top section for the version being rewritten.
previous_changelog() {
  local head="$1" version="$2" raw
  PREV_CHANGELOG=""
  git -C "$ROOT" cat-file -e "$head:CHANGELOG.md" 2>/dev/null || return 0
  raw="$(git -C "$ROOT" show "$head:CHANGELOG.md")"
  PREV_CHANGELOG="$(printf '%s\n' "$raw" | awk -v ver="$version" '
    BEGIN { phase = "head" }
    phase == "head" && ($0 == "# 更新日志" || $0 == "") { next }
    phase == "head" { phase = "body" }
    phase == "body" && !skipping && $0 == "## v" ver { skipping = 1; next }
    skipping && $0 ~ /^## / { skipping = 0 }
    skipping { next }
    { print }
  ')"
}

# Optional curated release notes for a version, stored separately from
# CHANGELOG.md so integration branches never modify CHANGELOG.md before
# release/next runs Release Gate.
curated_release_notes() {
  local head="$1" version="$2" path raw
  CURATED_NOTES=""
  path="docs/releases/v${version}.md"
  git -C "$ROOT" cat-file -e "${head}:${path}" 2>/dev/null || return 0
  raw="$(git -C "$ROOT" show "${head}:${path}")"
  CURATED_NOTES="$(printf '%s\n' "$raw" | awk -v ver="$version" '
    BEGIN { started = 0 }
    !started && ($0 == "" || $0 == "# v" ver || $0 == "## v" ver) { next }
    { started = 1; lines[++n] = $0 }
    END {
      while (n > 0 && lines[n] ~ /^[[:space:]]*$/) n--
      for (i = 1; i <= n; i++) print lines[i]
    }
  ')"
}

first_line() {
  local line
  while IFS= read -r line || [[ -n "$line" ]]; do
    [[ "$line" =~ [^[:space:]] ]] || continue
    if [[ "${#line}" -gt 100 ]]; then
      printf '%s…\n' "${line:0:100}"
    else
      printf '%s\n' "$line"
    fi
    return
  done <<< "$BODY"
}

report_conclusion() {
  local ref="$1" path="$2" line
  line="$(git -C "$ROOT" show "${ref}:${path}" 2>/dev/null | grep -m 1 '^- 结论：' || true)"
  line="${line#- 结论：}"
  line="${line%$'\r'}"
  printf '%s\n' "$line"
}

emit_verification() {
  local head="$1" repo="$2" issue="$3" report conclusion link
  report="docs/test-reports/issue-${issue}/report.md"
  if git -C "$ROOT" cat-file -e "${head}:${report}" 2>/dev/null; then
    conclusion="$(report_conclusion "$head" "$report")"
    [[ -n "$conclusion" ]] || conclusion="见报告"
    link="$report"
    if [[ -n "$repo" ]]; then
      link="https://github.com/${repo}/blob/${head}/${report}"
    fi
    printf -- '- 结论：%s\n- 报告：[%s](%s)\n' "$conclusion" "$report" "$link"
  else
    printf -- '- 结论：由 PR CI 三端自动化单测与轻量 `tests/e2e` 覆盖（如涉及 OS 原生特性，请按 `docs/multi-platform-testing.md` 使用 Alpha / Pre-version 成品包补充验证并在评论记录结果）\n'
  fi
}

emit_issue_report() {
  local head="$1" repo="$2" issue="$3" report content base
  report="docs/test-reports/issue-${issue}/report.md"
  if git -C "$ROOT" cat-file -e "${head}:${report}" 2>/dev/null; then
    content="$(git -C "$ROOT" show "${head}:${report}")"
    if [[ -n "$repo" ]]; then
      base="https://github.com/${repo}/blob/${head}/docs/test-reports/issue-${issue}/"
      content="$(printf '%s\n' "$content" | sed -E "s@\]\(([^h#/][^)]*)\)@](${base}\1)@g")"
    fi
    printf '%s\n' "$content"
  else
    printf '## 多系统验证\n\n'
    emit_verification "$head" "$repo" "$issue"
  fi
}

install_downloads() {
  local version="$1"
  cat <<EOF
### Downloads
- macOS Apple Silicon (\`arm64\`): \`Sonar-${version}-darwin-arm64.dmg\` / \`.zip\`
- macOS Intel (\`amd64\`): \`Sonar-${version}-darwin-amd64.dmg\` / \`.zip\`
- Windows (\`amd64\` / \`arm64\`): \`Sonar-${version}-windows-amd64-setup.exe\` / \`Sonar-${version}-windows-arm64-setup.exe\`（安装包），或便携版 \`Sonar-${version}-windows-amd64.zip\` / \`Sonar-${version}-windows-arm64.zip\`
- Linux (\`amd64\` / \`arm64\`): \`sonar-${version}-linux-amd64.tar.gz\` / \`sonar-${version}-linux-arm64.tar.gz\`
- Android 13+ (\`arm64\`, \`x86_64\`): \`Sonar-${version}-android.apk\`
EOF
}

install_alpha() {
  local repo="$1" commit="$2" tag="$3" version="$4"
  cat <<EOF
### Quick Install on macOS (recommended, no Gatekeeper quarantine)
\`\`\`bash
curl -fsSL https://raw.githubusercontent.com/${repo}/${commit}/packaging/macos/install.sh | bash -s -- --version ${tag}
\`\`\`

EOF
  install_downloads "$version"
  cat <<EOF

> **macOS note**: Builds are signed with Developer ID and notarized by Apple, so browser downloads open normally. If you are upgrading from an ad-hoc build, grant system permissions such as Full Disk Access once more after this update.
EOF
}

install_preversion() {
  local repo="$1" commit="$2" tag="$3" version="$4"
  cat <<EOF
### Quick Install on macOS (recommended, no Gatekeeper quarantine)
\`\`\`bash
curl -fsSL https://raw.githubusercontent.com/${repo}/${commit}/packaging/macos/install.sh | bash -s -- --version ${tag}
\`\`\`

EOF
  install_downloads "$version"
  cat <<EOF

> **macOS note**: Builds are signed with Developer ID and notarized by Apple, so browser downloads open normally. If you are upgrading from an ad-hoc build, grant system permissions such as Full Disk Access once more after this update.
EOF
}

install_main() {
  local repo="$1" tag="$2" version="$3"
  cat <<EOF
### Quick Install on macOS (recommended, no Gatekeeper quarantine)
\`\`\`bash
curl -fsSL https://raw.githubusercontent.com/${repo}/main/packaging/macos/install.sh | bash -s -- --version ${tag}
\`\`\`

EOF
  install_downloads "$version"
  cat <<EOF

> **macOS note**: Builds are signed with Developer ID and notarized by Apple, so browser downloads open normally. If you are upgrading from an ad-hoc build, grant system permissions such as Full Disk Access once more after this update.
EOF
}

base=""
base_branch=""
head=""
branch=""
repo=""
online=0
channel=""
version=""
tag=""
sha=""
commit=""
pr=""

parse_args() {
  while [[ $# -gt 0 ]]; do
    case "$1" in
      --base) base="${2-}"; shift 2 ;;
      --base-branch) base_branch="${2-}"; shift 2 ;;
      --head) head="${2-}"; shift 2 ;;
      --branch) branch="${2-}"; shift 2 ;;
      --repo) repo="${2-}"; shift 2 ;;
      --online) online=1; shift ;;
      --channel) channel="${2-}"; shift 2 ;;
      --version) version="${2-}"; shift 2 ;;
      --tag) tag="${2-}"; shift 2 ;;
      --sha) sha="${2-}"; shift 2 ;;
      --commit) commit="${2-}"; shift 2 ;;
      --pr) pr="${2-}"; shift 2 ;;
      *) die "unknown argument: $1" ;;
    esac
  done
}

cmd="${1:-}"
[[ -n "$cmd" ]] || die "missing command"
shift
parse_args "$@"

case "$cmd" in
  check)
    [[ -n "$base" && -n "$head" && -n "$branch" ]] || die "check needs --base, --head, and --branch"
    added_notes "$base" "$head"
    require_feature_note "$branch"
    read_changeset "$ROOT/$NOTE"
    if [[ "$online" -eq 1 ]]; then
      [[ -n "$repo" ]] || die "--online needs --repo"
      state="$(gh issue view "$ISSUE" --repo "$repo" --json state --jq .state)" || die "issue #$ISSUE was not found in $repo"
      [[ "$state" == "OPEN" ]] || die "issue #$ISSUE is $state; expected OPEN"
      issue_type="$(gh issue view "$ISSUE" --repo "$repo" --json issueType --jq '.issueType.name // ""')" || die "issue #$ISSUE was not found in $repo"
      case "$issue_type" in
        Bug|Feature) ;;
        "") die "issue #$ISSUE has no type. Bug fixes use Bug; features and improvements use Feature. Example: gh issue edit $ISSUE --repo $repo --type Feature" ;;
        *) die "issue #$ISSUE has type $issue_type; expected Bug or Feature" ;;
      esac
      echo "ok $NOTE issue #$ISSUE ($issue_type)"
    else
      echo "ok $NOTE issue #$ISSUE"
    fi
    ;;
  collect)
    [[ -n "$head" ]] || die "collect needs --head"
    added_notes "$base" "$head"
    notes_newest_first "$head"
    emit_notes "$repo"
    ;;
  pr-title)
    [[ -n "$base" && -n "$head" && -n "$branch" ]] || die "pr-title needs --base, --head, and --branch"
    added_notes "$base" "$head"
    require_feature_note "$branch"
    read_changeset "$ROOT/$NOTE"
    first_line
    ;;
  pr-body)
    [[ -n "$base" && -n "$head" && -n "$branch" ]] || die "pr-body needs --base, --head, and --branch"
    added_notes "$base" "$head"
    require_feature_note "$branch"
    read_changeset "$ROOT/$NOTE"
    # Issues stay open for integration-branch PRs; only the default branch closes them.
    closing="Closes"
    [[ -z "$base_branch" || "$base_branch" == "main" ]] || closing="Refs"
    printf '## Summary\n\n%s\n\n%s #%s\n\n## Test plan\n\n- [ ] CI 通过\n- [ ] 对照 Issue 里的验收标准核对过\n\n## 多系统验证\n\n' "$BODY" "$closing" "$ISSUE"
    emit_verification "$head" "$repo" "$ISSUE"
    ;;
  verification)
    [[ -n "$base" && -n "$head" && -n "$branch" ]] || die "verification needs --base, --head, and --branch"
    added_notes "$base" "$head"
    require_feature_note "$branch"
    read_changeset "$ROOT/$NOTE"
    emit_verification "$head" "$repo" "$ISSUE"
    ;;
  issue-report)
    [[ -n "$base" && -n "$head" && -n "$branch" ]] || die "issue-report needs --base, --head, and --branch"
    added_notes "$base" "$head"
    require_feature_note "$branch"
    read_changeset "$ROOT/$NOTE"
    emit_issue_report "$head" "$repo" "$ISSUE"
    ;;
  issues)
    [[ -n "$base" && -n "$head" && -n "$branch" ]] || die "issues needs --base, --head, and --branch"
    added_notes "$base" "$head"
    require_feature_note "$branch"
    read_changeset "$ROOT/$NOTE"
    echo "$ISSUE"
    ;;
  pending)
    [[ -n "$head" ]] || die "pending needs --head"
    added_notes "$base" "$head"
    notes_newest_first "$head"
    if [[ "${#ORDERED[@]}" -eq 0 ]]; then
      exit 2
    fi
    emit_notes "$repo"
    ;;
  changelog)
    [[ -n "$head" && -n "$version" ]] || die "changelog needs --head and --version"
    added_notes "$base" "$head"
    notes_newest_first "$head"
    if [[ "${#ORDERED[@]}" -eq 0 ]]; then
      exit 2
    fi
    curated_release_notes "$head" "$version"
    previous_changelog "$head" "$version"
    printf '# 更新日志\n\n## v%s\n\n' "$version"
    if [[ -n "$CURATED_NOTES" ]]; then
      printf '%s\n\n' "$CURATED_NOTES"
    else
      emit_notes "$repo"
    fi
    if [[ "${PREV_CHANGELOG:-}" =~ [^[:space:]] ]]; then
      printf '%s\n' "$PREV_CHANGELOG"
    fi
    ;;
  notes)
    [[ -n "$head" && -n "$channel" && -n "$repo" && -n "$version" && -n "$tag" && -n "$sha" && -n "$commit" ]] || die "notes needs --channel, --head, --repo, --version, --tag, --sha, and --commit"
    added_notes "$base" "$head"
    notes_newest_first "$head"
    case "$channel" in
      alpha)
        [[ -n "$branch" ]] || die "alpha notes need --branch"
        if [[ -n "$pr" ]]; then
          printf 'Alpha build automatically published from PR #%s (`%s` @ `%s`).\n\n' "$pr" "$branch" "$sha"
        else
          printf 'Alpha build automatically published from `%s` @ `%s`.\n\n' "$branch" "$sha"
        fi
        printf '## 更新\n\n'
        emit_notes "$repo"
        echo
        install_alpha "$repo" "$commit" "$tag" "$version"
        ;;
      preversion)
        if [[ -n "$pr" ]]; then
          printf 'Pre-version (RC) build published from Release PR #%s (`release/next` @ `%s`) after full unit tests and multi-system E2E passed.\n\n' "$pr" "$sha"
        else
          printf 'Pre-version (RC) build published from `release/next` @ `%s` after full unit tests and multi-system E2E passed.\n\n' "$sha"
        fi
        printf '## 更新\n\n'
        curated_release_notes "$head" "${version%%-rc.*}"
        if [[ -n "$CURATED_NOTES" ]]; then
          printf '%s\n' "$CURATED_NOTES"
        else
          emit_notes "$repo"
        fi
        echo
        install_preversion "$repo" "$commit" "$tag" "$version"
        ;;
      main)
        printf '## 更新\n\n'
        curated_release_notes "$head" "$version"
        if [[ -n "$CURATED_NOTES" ]]; then
          printf '%s\n' "$CURATED_NOTES"
        else
          emit_notes "$repo"
        fi
        echo
        install_main "$repo" "$tag" "$version"
        ;;
      *)
        die "unknown channel: $channel"
        ;;
    esac
    ;;
  *)
    die "unknown command: $cmd"
    ;;
esac

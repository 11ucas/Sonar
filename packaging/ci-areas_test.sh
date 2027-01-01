#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
AREAS="$ROOT/packaging/ci-areas.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# areas_for prints the areas that would run for the given changed paths.
areas_for() {
  printf '%s\n' "$@" | "$AREAS" --stdin | sed -n 's/=true$//p' | tr '\n' ' '
}

expect() {
  local desc="$1" want="$2"
  shift 2
  local got
  got="$(areas_for "$@")"
  [[ "$got" == "$want" ]] || fail "${desc}: got '${got}', want '${want}'"
}

expect_desktop() {
  local desc="$1"
  shift
  local got
  got="$(areas_for "$@")"
  [[ "$got" == *linux* && "$got" == *windows* ]] || fail "${desc}: desktop areas missing (got '${got}')"
  [[ "$got" != *macos* ]] || fail "${desc}: macOS should not run (got '${got}')"
  [[ "$got" != *ios* ]] || fail "${desc}: iOS should not run (got '${got}')"
  [[ "$got" != *android* ]] || fail "${desc}: Android should not run (got '${got}')"
}

# --- CI scheduling changes use the fast (non-macOS) runner set ------------

ci_only="linux windows android website connectivity bridge "

expect "workflow edit uses fast runners" "$ci_only" ".github/workflows/ci.yml"
expect "classifier edit uses fast runners" "$ci_only" "packaging/ci-areas.sh"
expect "gate edit uses fast runners" "$ci_only" "packaging/ci-gate.sh" "packaging/ci-gate_test.sh"
expect "alpha command edit uses fast runners" "$ci_only" "packaging/alpha-command.sh"
expect "alpha comment edit uses fast runners" "$ci_only" "packaging/alpha-comment.sh"
expect "release assets edit uses fast runners" "$ci_only" "packaging/release-assets.sh"
expect "release retry edit uses fast runners" "$ci_only" "packaging/release-retry.sh" "packaging/release-schedule.sh" "packaging/release-pr.sh"
expect "publish release edit uses fast runners" "$ci_only" "packaging/publish-release.sh"
expect "CI edit plus docs stays fast" "$ci_only" \
  ".github/workflows/ci.yml" "README.md" ".changesets/x.md"
expect "CI edit plus workflow-only files stays fast" "$ci_only" \
  ".github/workflows/e2e.yml" ".github/workflows/release-gate.yml"
# A CI edit that also touches real code must keep that code's full coverage.
expect "CI edit plus darwin code still runs macOS" \
  "linux macos windows ios android " \
  ".github/workflows/ci.yml" "internal/nativetag/tags.go"
expect "CI edit plus mobile code still runs iOS/Android" \
  "linux ios android " \
  ".github/workflows/ci.yml" "cmd/mobile/sonar.go"
expect "CI edit plus desktop UI keeps desktop coverage" \
  "linux windows " \
  ".github/workflows/ci.yml" "internal/ui/mainwin/app.go"

# --- always-on inputs ------------------------------------------------------

expect "go.mod runs everything that compiles Go" "linux macos windows ios android " "go.mod"
expect "go.sum runs everything that compiles Go" "linux macos windows ios android " "go.sum"
expect "VERSION runs every Go build" "linux macos windows ios android " "VERSION"

# --- documentation and repo metadata --------------------------------------

expect "markdown is inert" "" "README.md" "docs/remote-hosts.md"
expect "changesets are inert" "" ".changesets/ci-path-filters.md"
expect "agent metadata is inert" "" ".agents/skills/x/SKILL.md" ".cursor/rules"
expect "license is inert" "" "LICENSE" ".gitignore"

# --- README media feeds the website asset manifest ------------------------

expect "readme media builds the website only" "website " "docs/readme/zh/01-platforms.png"

# --- desktop-only code ----------------------------------------------------

expect_desktop "shared UI" "internal/ui/mainwin/app.go" "internal/ui/theme/theme.go" "internal/ui/glassui/scope.go"
expect_desktop "liquid glass module" "liquidglass/button.go"
expect_desktop "packaging scripts" "packaging/windows/build-zip.sh" "packaging/macos/build-app.sh"

# The desktop entrypoint owns darwin-only wiring (menus, tray, permissions), so
# it keeps the macOS suite even though it is not shared UI.
expect "desktop entrypoint" "linux macos windows " "cmd/sonar/main.go"

# --- macOS-specific code --------------------------------------------------

for p in internal/nativetag/tags.go internal/provider/local/native_metadata_darwin.go \
  internal/search/system_darwin.go internal/store/store.go internal/recent/collect_darwin.go \
  internal/systemclipboard/backend_darwin.go internal/trash/platform_darwin.go \
  internal/icloud/dataless_darwin.go internal/index/ctime_darwin.go \
  internal/fileops/default_folder_darwin.go internal/locations/platform_darwin.go \
  internal/favorites/platform_darwin.go internal/dirsize/mount_darwin.go \
  internal/nativeicon/nativeicon_darwin.go internal/updater/proxy_darwin.go \
  internal/ui/mainwin/locations_darwin.go; do
  got="$(areas_for "$p")"
  [[ "$got" == *macos* ]] || fail "${p}: macOS missing (got '${got}')"
  [[ "$got" == *linux* && "$got" == *windows* ]] || fail "${p}: desktop tests missing (got '${got}')"
done

# macOS runtime code hidden in a shared file still tags the macOS job.
got="$(areas_for internal/config/config.go)"
[[ "$got" == *macos* ]] || fail "internal/config: macOS missing (got '${got}')"

# --- gomobile closure (iOS + Android) -------------------------------------

for p in cmd/mobile/sonar.go internal/engine/engine.go internal/provider/ssh/ssh_provider.go \
  internal/transfer/transfer.go internal/sync/types.go internal/updater/updater.go \
  internal/imageedit/image_editor.go internal/preview/manager.go plugins/embed.go; do
  got="$(areas_for "$p")"
  [[ "$got" == *ios* && "$got" == *android* ]] || fail "${p}: mobile jobs missing (got '${got}')"
done

# Desktop-only packages must not drag in the gomobile build.
for p in internal/ui/mainwin/app.go internal/ui/theme/theme.go internal/gitops/gitops.go \
  internal/dircount/dircount.go internal/shortcut/shortcut.go internal/osmenu/osmenu.go; do
  got="$(areas_for "$p")"
  [[ "$got" != *ios* && "$got" != *android* ]] || fail "${p}: mobile jobs should be skipped (got '${got}')"
done

# --- language bridges -----------------------------------------------------

expect "iOS project" "ios " "ios/Sonar/SonarApp.swift" "ios/SonarTests/MobileLogicTests.swift"
expect "Android project" "android " "android/app/build.gradle.kts" \
  "android/app/src/main/java/io/github/sonarapp/MainActivity.kt"
expect "website" "website " "website/package.json" "website/src/app/page.tsx"
expect "connectivity relay" "connectivity " "connectivity/src/index.ts"
expect "issue bridge" "bridge " "issue-bridge/src/index.ts"
expect "built-in plugins" "linux windows ios android " "plugins/embed.go" "plugins/markdown/manifest.json"
expect "E2E suite" "linux macos windows " "tests/e2e/core_e2e_test.go"

# --- dependency lists must match reality ---------------------------------

# Coverage, not literal equality: list entries may be package prefixes (for
# example `internal/provider` covers its local/remote/s3/ssh children), so every
# real dependency of cmd/mobile must be matched by some entry, and every entry
# must still match a dependency.
mobile_deps="$(cd "$ROOT" && go list -deps ./cmd/mobile 2>/dev/null \
  | sed -n 's#^github.com/11ucas/sonar/##p' | sed '/^cmd\/mobile$/d' | sort)"
listed="$(sed -n '/^MOBILE_PACKAGES="$/,/^"$/p' "$AREAS" | sed '1d;$d')"
while IFS= read -r dep; do
  matched=0
  while IFS= read -r entry; do
    case "$dep" in
      "$entry"|"$entry"/*) matched=1 ;;
    esac
  done <<< "$listed"
  [[ "$matched" -eq 1 ]] || fail "MOBILE_PACKAGES is missing $dep (new dependency of ./cmd/mobile?)"
done <<< "$mobile_deps"

while IFS= read -r entry; do
  matched=0
  while IFS= read -r dep; do
    case "$dep" in
      "$entry"|"$entry"/*) matched=1 ;;
    esac
  done <<< "$mobile_deps"
  [[ "$matched" -eq 1 ]] || fail "MOBILE_PACKAGES entry $entry no longer reaches ./cmd/mobile"
done <<< "$listed"

# Every darwin-fenced Go file must reach the macOS job.
while IFS= read -r f; do
  got="$(areas_for "$f")"
  [[ "$got" == *macos* ]] || fail "${f}: darwin-fenced file did not trigger macOS (got '${got}')"
done < <(cd "$ROOT" && git ls-files '*_darwin*.go')

# The full-suite verdict is what main, release/next and workflow_call use.
all="$(cd "$ROOT" && "$AREAS" --all | sed -n 's/=true$//p' | tr '\n' ' ')"
[[ "$all" == "linux macos windows ios android website connectivity bridge " ]] \
  || fail "--all should enable every area, got '${all}'"

# Unknown inputs are treated as build-affecting instead of silently skipped.
unknown="$(areas_for "tooling/new-thing.bin" 2>/dev/null)"
[[ "$unknown" == "linux macos windows ios android website connectivity bridge " ]] \
  || fail "unknown path should run every area, got '${unknown}'"

# Real git mode must emit a verdict for every area.
verdict="$(cd "$ROOT" && "$AREAS" --base HEAD --head HEAD 2>/dev/null | wc -l | tr -d ' ')"
[[ "$verdict" == "8" ]] || fail "git mode should emit 8 verdicts, got ${verdict}"

# CI-only release notification scripts must stay off the macOS/iOS runner pool.
got="$(areas_for "packaging/release-gate-notify.sh" "packaging/release-gate-notify_test.sh")"
[[ "$got" != *macos* && "$got" != *ios* ]] || fail "release-gate-notify scripts should stay CI-only (got '${got}')"

echo "ok"

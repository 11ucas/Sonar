#!/usr/bin/env bash
# Classifies changed paths into CI areas so platform-heavy jobs (macOS, iOS,
# Android, website, connectivity) only run when a change can actually
# affect them. Every area maps 1:1 onto a ci.yml job:
#
#   linux        -> test-and-build      pure-Go suite, cross builds, Linux E2E
#   macos        -> macos-native-tags   full macOS unit suite + macOS E2E
#   windows      -> windows-unit-tests  Windows unit suite + Windows E2E
#   ios          -> ios-unit-tests      gomobile xcframework + simulator tests
#   android      -> android-unit-tests  gomobile AAR + Gradle unit tests
#   website      -> website             Next.js site build
#   connectivity -> connectivity        relay TypeScript tests
#   bridge       -> bridge              issue-bridge Worker TypeScript tests
#
# Alpha packaging is no longer part of PR CI; it is requested on demand with
# the /alpha PR comment workflow.

# Usage:
#   ./packaging/ci-areas.sh --all
#   ./packaging/ci-areas.sh --base origin/main --head HEAD
#   ./packaging/ci-areas.sh --path internal/ui/mainwin/app.go
#   printf '%s\n' internal/nativetag/tags.go | ./packaging/ci-areas.sh --stdin
#
# A pull request that only touches CI scheduling (this file, its tests, or
# .github/workflows/**) plus inert files is verified with the Ubuntu/Windows
# areas only: it cannot change product behaviour, and the daily Release Gate
# still runs every area including macOS and iOS.
#
# Prints one `<area>=true|false` line per area, ready for $GITHUB_OUTPUT.
set -euo pipefail

ALL_AREAS="linux macos windows ios android website connectivity bridge"
# Areas that verify CI scheduling without waiting on the macOS runner pool.
CI_ONLY_AREAS="linux windows android website connectivity bridge"
ON=" "

TOTAL_PATHS=0
CI_SCRIPT_SEEN=0
NON_CI_SEEN=0

usage() {
  # Print the header comment block (after the shebang) without the '# ' prefix.
  sed -n '2,/^[^#]/p' "$0" | sed '$d' | sed 's/^# \{0,1\}//'
}

enable() {
  local area
  for area in "$@"; do
    case " ${ON} " in
      *" ${area} "*) ;;
      *) ON="${ON}${area} " ;;
    esac
  done
}

enable_all() {
  enable ${ALL_AREAS}
}

# enable_mobile marks the shared gomobile closure, which feeds both the iOS and
# Android jobs.
enable_mobile() {
  enable ios android
}

enabled() {
  case " ${ON} " in
    *" $1 "*) return 0 ;;
    *) return 1 ;;
  esac
}

# Packages reachable from ./cmd/mobile (go list -deps ./cmd/mobile; identical
# for GOOS=ios and GOOS=android). packaging/ci-areas_test.sh re-runs go list and
# fails when this list drifts, so new dependencies cannot silently skip mobile
# coverage. Desktop-only packages (cmd/sonar, internal/ui/**, packaging) are
# deliberately absent.
MOBILE_PACKAGES="
internal/apply
internal/appresources
internal/compare
internal/config
internal/connectivity
internal/daemon
internal/dirsize
internal/engine
internal/execx
internal/favorites
internal/fileops
internal/i18n
internal/icloud
internal/imageedit
internal/index
internal/nativeicon
internal/nativetag
internal/netproxy
internal/oplog
internal/policy
internal/preview
internal/provider
internal/rcloneconf
internal/recent
internal/search
internal/semantic
internal/space
internal/store
internal/sync
internal/systemclipboard
internal/transfer
internal/trash
internal/updater
internal/version
plugins
"

# Packages whose runtime behaviour is macOS-specific (Finder tags and xattrs,
# Spotlight, launch services, TCC permissions, trash, system proxy, locale) or
# that contain darwin-fenced tests. Shared UI (internal/ui/**) is excluded on
# purpose: it is exercised on Linux and Windows, and the daily Release Gate
# still runs the whole macOS suite.
MACOS_PACKAGES="
internal/appresources
internal/config
internal/dirsize
internal/engine
internal/favorites
internal/fileops
internal/i18n
internal/icloud
internal/index
internal/locations
internal/nativeicon
internal/nativetag
internal/netproxy
internal/osmenu
internal/provider/local
internal/recent
internal/search
internal/shortcut
internal/store
internal/systemclipboard
internal/trash
internal/ui/spacehud
internal/updater
"

in_list() {
  local path="$1" pkg
  shift
  for pkg in "$@"; do
    case "$path" in
      "${pkg}"/*) return 0 ;;
    esac
  done
  return 1
}

classify_path() {
  local path="${1#./}" base
  base="${path##*/}"
  TOTAL_PATHS=$((TOTAL_PATHS + 1))

  # Editing the workflow or these scripts is verified by the fast set below
  # unless the same change also touches real code.
  case "$path" in
    .github/workflows/*|packaging/ci-areas.sh|packaging/ci-areas_test.sh|packaging/ci-gate.sh|packaging/ci-gate_test.sh|packaging/alpha-command.sh|packaging/alpha-command_test.sh|packaging/alpha-comment.sh|packaging/alpha-comment_test.sh|packaging/release-assets.sh|packaging/release-assets_test.sh|packaging/publish-release.sh|packaging/publish-release_test.sh|packaging/release-retry.sh|packaging/release-retry_test.sh|packaging/release-schedule.sh|packaging/release-schedule_test.sh|packaging/release-pr.sh|packaging/release-gate-status.sh|packaging/release-gate-notify.sh|packaging/release-gate-notify_test.sh)
      CI_SCRIPT_SEEN=1
      return 0
      ;;
    .github/*)
      # Templates, CODEOWNERS and dependabot config never build anything.
      return 0
      ;;
  esac

  # README media is content-hashed into the website asset manifest.
  case "$path" in
    docs/readme/*)
      enable website
      return 0
      ;;
  esac

  # Documentation, changesets and repo metadata never build or test a platform.
  case "$path" in
    *.md|docs/*|.changesets/*|.agents/*|.cursor/*|.gitignore|.gitattributes|LICENSE|skills-lock.json)
      return 0
      ;;
  esac

  NON_CI_SEEN=1

  case "$path" in
    go.mod|go.sum|VERSION)
      enable linux macos windows
      enable_mobile
      return 0
      ;;
    liquidglass/*)
      # Pure-Go component module with no darwin-fenced code; Linux and Windows
      # already run its tests, so macOS adds no coverage.
      enable linux windows
      return 0
      ;;
    connectivity/*)
      enable connectivity
      return 0
      ;;
    issue-bridge/*)
      enable bridge
      return 0
      ;;
    website/*)
      enable website
      return 0
      ;;
    ios/*)
      enable ios
      return 0
      ;;
    android/*)
      enable android
      return 0
      ;;
    packaging/*)
      enable linux windows
      return 0
      ;;
    tests/*)
      enable linux macos windows
      return 0
      ;;
    cmd/mobile/*)
      enable linux
      enable_mobile
      return 0
      ;;
    cmd/sonar/*)
      enable linux macos windows
      return 0
      ;;
    plugins/*)
      enable linux windows
      enable_mobile
      return 0
      ;;
  esac

  if [[ "$path" == internal/* ]]; then
    # Every internal package is compiled into the desktop app and its tests.
    enable linux windows
    if in_list "$path" ${MOBILE_PACKAGES}; then
      enable_mobile
    fi
    if in_list "$path" ${MACOS_PACKAGES}; then
      enable macos
    fi
    # A new darwin-fenced file can appear in a package that is not on the list
    # yet; compiling it on macOS catches typos and tag mistakes.
    case "$base" in
      *_darwin*) enable macos ;;
    esac
    return 0
  fi

  # Any other darwin-fenced source or test only compiles on macOS.
  case "$base" in
    *_darwin*)
      enable macos
      return 0
      ;;
  esac

  case "$path" in
    cmd/*|*.go)
      enable linux windows
      return 0
      ;;
    *)
      # Unknown inputs (new tooling, images, data files) can reach any
      # artifact; run every area instead of assuming they are inert.
      echo "ci-areas: unrecognized path ${path}; running every area" >&2
      enable_all
      return 0
      ;;
  esac
}

emit() {
  local area
  for area in ${ALL_AREAS}; do
    if enabled "${area}"; then
      printf '%s=true\n' "${area}"
    else
      printf '%s=false\n' "${area}"
    fi
  done
}

mode="git"
base="origin/main"
head="HEAD"
paths=()

while [[ $# -gt 0 ]]; do
  case "$1" in
    --all)
      mode="all"
      ;;
    --base)
      base="${2:?--base needs a ref}"
      shift
      ;;
    --head)
      head="${2:?--head needs a ref}"
      shift
      ;;
    --path)
      if [[ "${mode}" == "git" ]]; then
        mode="paths"
      fi
      paths+=("${2:?--path needs a value}")
      shift
      ;;
    --stdin)
      mode="stdin"
      ;;
    -h|--help)
      usage
      exit 0
      ;;
    *)
      echo "ci-areas: unknown argument: $1" >&2
      exit 2
      ;;
  esac
  shift
done

case "${mode}" in
  all)
    enable_all
    ;;
  paths)
    ;;
  stdin)
    while IFS= read -r path; do
      [[ -n "${path}" ]] || continue
      classify_path "${path}"
    done
    ;;
  git)
    merge_base="$(git merge-base "${base}" "${head}" 2>/dev/null || true)"
    if [[ -z "${merge_base}" ]]; then
      echo "ci-areas: no merge base for ${base}..${head}; comparing directly" >&2
      merge_base="${base}"
    fi
    changed="$(git diff --name-only --no-renames "${merge_base}" "${head}")"
    if [[ -z "${changed}" ]]; then
      echo "ci-areas: no changed files vs ${base}; running every area" >&2
      enable_all
    else
      while IFS= read -r path; do
        classify_path "${path}"
      done <<< "${changed}"
    fi
    ;;
esac

for path in ${paths[@]+"${paths[@]}"}; do
  classify_path "${path}"
done

# A CI-scheduling-only change is verified on the fast runners instead of the
# macOS pool. Anything that touches real code keeps the areas classified above.
if [[ "${TOTAL_PATHS}" -gt 0 && "${CI_SCRIPT_SEEN}" -eq 1 && "${NON_CI_SEEN}" -eq 0 ]]; then
  echo "ci-areas: CI scheduling change only; verifying with ${CI_ONLY_AREAS}" >&2
  enable ${CI_ONLY_AREAS}
fi

emit

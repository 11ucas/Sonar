#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
COMMENT="$ROOT/packaging/alpha-comment.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

render() {
  "$COMMENT" 11ucas/Sonar v0.4.0-alpha.test.abc1234 0.4.0-alpha.test.abc1234 abc1234 abc1234567890 feat/test "$1"
}

macos="$(render macos)"
[[ "${macos}" == *"macOS Apple Silicon"* ]] || fail "macos comment missing macOS section"
[[ "${macos}" == *'构建平台：`macos`'* ]] || fail "macos comment should render inline code without literal backslashes"
[[ "${macos}" == *"Quick install on macOS"* ]] || fail "macos comment missing install snippet"
[[ "${macos}" != *"Windows"* && "${macos}" != *"Linux"* && "${macos}" != *"Android"* ]] \
  || fail "macos comment should not mention unbuilt platforms"

linux="$(render linux)"
[[ "${linux}" == *"Linux"* ]] || fail "linux comment missing Linux section"
[[ "${linux}" != *"macOS"* && "${linux}" != *"Windows"* && "${linux}" != *"Android"* ]] \
  || fail "linux comment should not mention unbuilt platforms"
[[ "${linux}" != *"Quick install"* ]] || fail "linux comment should not include macOS install snippet"

all="$(render macos,linux,windows,android)"
for needle in "macOS Apple Silicon" "Windows" "Linux" "Android 13+" "Quick install on macOS"; do
  [[ "${all}" == *"${needle}"* ]] || fail "all comment missing ${needle}"
done

if "$COMMENT" 11ucas/Sonar v0.4.0 0.4.0 abc1234 abc feat/test "" >/dev/null 2>&1; then
  fail "invalid version should fail"
fi

echo "ok"

#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
ASSETS="$ROOT/packaging/release-assets.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

got="$("$ASSETS" list 1.2.3 alpha macos)"
want=$'Sonar-1.2.3-darwin-arm64.dmg\nSonar-1.2.3-darwin-arm64.zip\nSonar-1.2.3-darwin-amd64.dmg\nSonar-1.2.3-darwin-amd64.zip'
[[ "${got}" == "${want}" ]] || fail "macos list mismatch: '${got}'"

got="$("$ASSETS" list 1.2.3 alpha android,linux)"
want=$'sonar-1.2.3-linux-amd64.tar.gz\nsonar-1.2.3-linux-arm64.tar.gz\nSonar-1.2.3-android.apk'
[[ "${got}" == "${want}" ]] || fail "linux+android list mismatch: '${got}'"

all_list="$("$ASSETS" list 1.2.3 alpha all)"
count="$(printf '%s\n' "${all_list}" | wc -l | tr -d ' ')"
[[ "${count}" == "11" ]] || fail "all should list 11 files, got ${count}"

# Release channels always require every platform regardless of the platforms input.
forced="$("$ASSETS" list 1.2.3 main macos)"
[[ "${forced}" == "${all_list}" ]] || fail "main channel must force all platforms"

tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT

while IFS= read -r file; do
  : > "${tmp}/${file}"
done <<< "$("$ASSETS" list 1.2.3 alpha macos)"

if ! "$ASSETS" check "${tmp}" 1.2.3 alpha macos >/dev/null; then
  fail "check should pass when all selected files exist"
fi
if "$ASSETS" check "${tmp}" 1.2.3 alpha all >/dev/null 2>&1; then
  fail "check should fail when selected files are missing"
fi
if "$ASSETS" check "${tmp}" 1.2.3 alpha macos,linux >/dev/null 2>&1; then
  fail "check should fail when one selected platform is missing"
fi
if "$ASSETS" list 1.2.3 alpha "" >/dev/null 2>&1; then
  fail "empty platform list should fail"
fi
if "$ASSETS" list 1.2.3 alpha ios >/dev/null 2>&1; then
  fail "unknown platform should fail"
fi

echo "ok"

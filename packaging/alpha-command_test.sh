#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
CMD="$ROOT/packaging/alpha-command.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

expect_ok() {
  local desc="$1" body="$2" want="$3" got
  got="$("$CMD" parse "${body}")" || fail "${desc}: expected success"
  [[ "${got}" == "${want}" ]] || fail "${desc}: got '${got}', want '${want}'"
}

expect_fail() {
  local desc="$1" body="$2"
  if "$CMD" parse "${body}" >/dev/null 2>&1; then
    fail "${desc}: expected failure"
  fi
}

expect_ok "single platform" "/alpha macos" "macos"
expect_ok "leading spaces" "  /alpha   linux  " "linux"
expect_ok "platform order is canonical" "/alpha android macos" "macos,android"
expect_ok "comma separated" "/alpha windows,linux" "linux,windows"
expect_ok "aliases" "/alpha mac darwin win" "macos,windows"
expect_ok "all expands" "/alpha all" "macos,linux,windows,android"
expect_ok "all wins over others" "/alpha android all" "macos,linux,windows,android"
expect_ok "multiline comment finds command line" $'Looks good to me\n  /alpha macos windows\nThanks' "macos,windows"
expect_ok "case insensitive" "/alpha MACOS" "macos"
expect_ok "crlf comment" $'/alpha macos\r' "macos"

expect_fail "missing args" "/alpha"
expect_fail "unknown platform" "/alpha ios"
expect_fail "no command" "please build it"
expect_fail "inline mention only" "run /alpha macos please"
expect_fail "wrong command name" "/alpha2 macos"

echo "ok"

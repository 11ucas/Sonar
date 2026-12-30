#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
GATE="$ROOT/packaging/ci-gate.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

# run_gate evaluates the gate script with the given overrides. Anything not
# overridden defaults to a passing run with every area enabled.
run_gate() {
  env \
    RES_CHANGES=success RES_CHANGESET=success \
    RES_LINUX=success RES_MACOS=success RES_WINDOWS=success \
    RES_CONNECTIVITY=success RES_WEBSITE=success RES_WYSIWYG=success \
    RES_ANDROID=success RES_IOS=success \
    AREA_LINUX=true AREA_MACOS=true AREA_WINDOWS=true \
    AREA_CONNECTIVITY=true AREA_WEBSITE=true AREA_WYSIWYG=true \
    AREA_ANDROID=true AREA_IOS=true \
    REF=refs/heads/feat/example-2026-12-24 \
    "$@" \
    "$GATE"
}

expect_pass() {
  local desc="$1"
  shift
  if ! run_gate "$@" > /tmp/ci-gate.out 2>&1; then
    cat /tmp/ci-gate.out >&2
    fail "${desc}: expected pass"
  fi
}

expect_fail() {
  local desc="$1"
  shift
  if run_gate "$@" > /tmp/ci-gate.out 2>&1; then
    cat /tmp/ci-gate.out >&2
    fail "${desc}: expected failure"
  fi
}

# --- passing shapes -------------------------------------------------------

expect_pass "every area ran"

expect_pass "every area ran (iOS consolidated into macOS)" \
  IOS_IN_MACOS=true RES_IOS=skipped

expect_pass "iOS-only PR runs standalone ios-unit-tests" \
  AREA_MACOS=false RES_MACOS=skipped AREA_IOS=true RES_IOS=success IOS_IN_MACOS=false

expect_pass "path-filtered desktop-only PR" \
  RES_MACOS=skipped RES_ANDROID=skipped RES_IOS=skipped \
  AREA_MACOS=false AREA_ANDROID=false AREA_IOS=false

expect_pass "docs-only PR (every job skipped)" \
  RES_LINUX=skipped RES_MACOS=skipped RES_WINDOWS=skipped \
  RES_CONNECTIVITY=skipped RES_WEBSITE=skipped RES_WYSIWYG=skipped \
  RES_ANDROID=skipped RES_IOS=skipped \
  AREA_LINUX=false AREA_MACOS=false AREA_WINDOWS=false \
  AREA_CONNECTIVITY=false AREA_WEBSITE=false AREA_WYSIWYG=false \
  AREA_ANDROID=false AREA_IOS=false

expect_pass "main push ignores changeset-check" \
  REF=refs/heads/main RES_CHANGESET=skipped

# --- blocking shapes -----------------------------------------------------

expect_fail "required job skipped" RES_IOS=skipped
expect_fail "required job failed" RES_MACOS=failure
expect_fail "required job cancelled" RES_ANDROID=cancelled
expect_fail "required job abandoned (runner never picked it up)" RES_IOS=abandoned
expect_fail "required job startup_failure" RES_IOS=startup_failure
expect_fail "required job neutral" RES_IOS=neutral
expect_fail "unexpected run when not required" AREA_MACOS=false
expect_fail "skipped job on a docs-only PR still runs" \
  RES_LINUX=skipped AREA_LINUX=false RES_MACOS=success AREA_MACOS=false
expect_fail "changes job crashed" RES_CHANGES=failure
expect_fail "changeset-check failed" RES_CHANGESET=failure
expect_fail "changeset-check skipped on a feature branch" RES_CHANGESET=skipped
expect_fail "missing area verdict" AREA_WINDOWS=
expect_fail "consolidated iOS fails when macOS failed" \
  IOS_IN_MACOS=true RES_MACOS=abandoned RES_IOS=skipped
expect_fail "consolidated iOS fails when standalone ios-unit-tests also ran" \
  IOS_IN_MACOS=true RES_MACOS=success RES_IOS=success
expect_fail "consolidated iOS fails when AREA_MACOS is false" \
  IOS_IN_MACOS=true AREA_MACOS=false RES_MACOS=skipped RES_IOS=skipped

echo "ok"

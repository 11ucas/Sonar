#!/usr/bin/env bash
# Decides whether a CI run passed, taking the path-filter verdicts from the
# `changes` job into account.
#
# A path-filtered job is expected to be `skipped` when its area is false, and
# `success` when its area is true. Anything else blocks the PR:
#   - expected=true  but skipped / failed / cancelled -> fail
#   - expected=false but ran                          -> fail
#   - area output missing (changes job crashed)       -> fail
#
# Environment (all set from needs.* in ci.yml):
#   RES_CHANGES, RES_CHANGESET
#   RES_LINUX, RES_MACOS, RES_WINDOWS, RES_CONNECTIVITY, RES_WEBSITE,
#   RES_WYSIWYG, RES_ANDROID, RES_IOS
#   AREA_LINUX, AREA_MACOS, AREA_WINDOWS, AREA_CONNECTIVITY, AREA_WEBSITE,
#   AREA_WYSIWYG, AREA_ANDROID, AREA_IOS
#   REF
#
# Exits 0 when every expectation holds, 1 otherwise.
set -euo pipefail

failed=0

fail() {
  echo "pr-gate: $*" >&2
  failed=1
}

verify_area() {
  local area="$1" expected="${2:-}" result="${3:-}"
  echo "${area}: expected=${expected:-<missing>} result=${result:-<missing>}"
  case "${expected}" in
    true)
      if [[ "${result}" != "success" ]]; then
        fail "${area} was required but did not pass (got ${result:-<missing>})"
      fi
      ;;
    false)
      if [[ "${result}" != "skipped" ]]; then
        fail "${area} was not required but ran (got ${result:-<missing>})"
      fi
      ;;
    *)
      fail "${area} has no path-filter verdict; the changes job did not run"
      ;;
  esac
}

if [[ "${RES_CHANGES:-}" != "success" ]]; then
  fail "changes job did not pass (got ${RES_CHANGES:-<missing>})"
fi

verify_area test-and-build "${AREA_LINUX:-}" "${RES_LINUX:-}"
verify_area macos-native-tags "${AREA_MACOS:-}" "${RES_MACOS:-}"
verify_area windows-unit-tests "${AREA_WINDOWS:-}" "${RES_WINDOWS:-}"
verify_area connectivity "${AREA_CONNECTIVITY:-}" "${RES_CONNECTIVITY:-}"
verify_area website "${AREA_WEBSITE:-}" "${RES_WEBSITE:-}"
verify_area wysiwyg-tests "${AREA_WYSIWYG:-}" "${RES_WYSIWYG:-}"
verify_area android-unit-tests "${AREA_ANDROID:-}" "${RES_ANDROID:-}"
if [[ "${IOS_IN_MACOS:-false}" == "true" ]]; then
  echo "ios-unit-tests: consolidated into macos-native-tags (expected=skipped result=${RES_IOS:-<missing>})"
  if [[ "${AREA_MACOS:-}" != "true" || "${AREA_IOS:-}" != "true" ]]; then
    fail "IOS_IN_MACOS=true requires both AREA_MACOS=true and AREA_IOS=true"
  fi
  if [[ "${RES_MACOS:-}" != "success" ]]; then
    fail "ios-unit-tests was consolidated into macos-native-tags, which did not pass (got ${RES_MACOS:-<missing>})"
  fi
  if [[ "${RES_IOS:-}" != "skipped" ]]; then
    fail "ios-unit-tests should be skipped when consolidated into macos-native-tags (got ${RES_IOS:-<missing>})"
  fi
else
  verify_area ios-unit-tests "${AREA_IOS:-}" "${RES_IOS:-}"
fi

case "${REF:-}" in
  refs/heads/feat/*|refs/heads/fix/*)
    echo "changeset-check: result=${RES_CHANGESET:-<missing>}"
    if [[ "${RES_CHANGESET:-}" != "success" ]]; then
      fail "changeset-check did not pass (got ${RES_CHANGESET:-<missing>})"
    fi
    ;;
esac

if [[ "${failed}" -ne 0 ]]; then
  echo "PR Gate failed: required checks did not match the path-filter verdicts." >&2
  exit 1
fi

echo "PR Gate passed."

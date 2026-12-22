#!/usr/bin/env bash
set -euo pipefail

# Submits a macOS artifact (.app, .dmg, .zip, .pkg) to Apple's notary service,
# waits for the result, and staples + validates the notarization ticket.
#
# Required environment:
#   SONAR_NOTARY_KEY_PATH     path to the App Store Connect API .p8 key
#   SONAR_NOTARY_KEY_ID       API key ID
#   SONAR_NOTARY_ISSUER_ID    App Store Connect issuer ID

die() {
  echo "Error: $*" >&2
  exit 1
}

TARGET="${1:-}"
[[ -n "${TARGET}" ]] || die "usage: $0 <path-to-.app/.dmg/.zip/.pkg>"
[[ -e "${TARGET}" ]] || die "artifact not found: ${TARGET}"
[[ "$(uname -s)" == "Darwin" ]] || die "notarization requires macOS"

for var in SONAR_NOTARY_KEY_PATH SONAR_NOTARY_KEY_ID SONAR_NOTARY_ISSUER_ID; do
  if [[ -z "${!var:-}" ]]; then
    die "required environment variable ${var} is not set"
  fi
done
[[ -f "${SONAR_NOTARY_KEY_PATH}" ]] || die "notary key not found: ${SONAR_NOTARY_KEY_PATH}"
command -v xcrun >/dev/null 2>&1 || die "xcrun is required for notarization"

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/sonar-notary.XXXXXX")"
trap 'rm -rf "${TMP_DIR}"' EXIT

SUBMIT_PATH="${TARGET}"
if [[ -d "${TARGET}" && "${TARGET}" == *.app ]]; then
  SUBMIT_PATH="${TMP_DIR}/Sonar-notarize.zip"
  echo "==> Creating temporary archive for notarization"
  ditto -c -k --keepParent "${TARGET}" "${SUBMIT_PATH}"
fi

RESULT_JSON="${TMP_DIR}/result.json"
echo "==> Submitting ${TARGET} to Apple notary service (this can take a few minutes)"
set +e
xcrun notarytool submit "${SUBMIT_PATH}" \
  --key "${SONAR_NOTARY_KEY_PATH}" \
  --key-id "${SONAR_NOTARY_KEY_ID}" \
  --issuer "${SONAR_NOTARY_ISSUER_ID}" \
  --wait \
  --output-format json > "${RESULT_JSON}"
SUBMIT_EXIT=$?
set -e

json_field() {
  local file="$1" key="$2"
  if command -v python3 >/dev/null 2>&1; then
    python3 -c 'import json, sys; print(json.load(open(sys.argv[1])).get(sys.argv[2], ""))' "${file}" "${key}"
  else
    sed -n "s/.*\"${key}\"[[:space:]]*:[[:space:]]*\"\([^\"]*\)\".*/\1/p" "${file}" | head -n 1
  fi
}

STATUS="$(json_field "${RESULT_JSON}" status 2>/dev/null || true)"
SUBMISSION_ID="$(json_field "${RESULT_JSON}" id 2>/dev/null || true)"
if [[ -s "${RESULT_JSON}" ]]; then
  cat "${RESULT_JSON}"
  echo
fi

if [[ ${SUBMIT_EXIT} -ne 0 || "${STATUS}" != "Accepted" ]]; then
  echo "Error: notarization failed for ${TARGET} (status: ${STATUS:-unknown})" >&2
  if [[ -n "${SUBMISSION_ID}" ]]; then
    echo "==> Notarization log for submission ${SUBMISSION_ID}" >&2
    xcrun notarytool log "${SUBMISSION_ID}" \
      --key "${SONAR_NOTARY_KEY_PATH}" \
      --key-id "${SONAR_NOTARY_KEY_ID}" \
      --issuer "${SONAR_NOTARY_ISSUER_ID}" >&2 || true
  fi
  exit 1
fi

echo "==> Stapling notarization ticket to ${TARGET}"
xcrun stapler staple "${TARGET}"
xcrun stapler validate "${TARGET}"
echo "==> Notarization and stapling succeeded for ${TARGET}"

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
SUBMIT_ERR="${TMP_DIR}/submit.err"

json_field() {
  local file="$1" key="$2"
  if command -v python3 >/dev/null 2>&1; then
    python3 -c 'import json, sys; print(json.load(open(sys.argv[1])).get(sys.argv[2], ""))' "${file}" "${key}"
  else
    sed -n "s/.*\"${key}\"[[:space:]]*:[[:space:]]*\"\([^\"]*\)\".*/\1/p" "${file}" | head -n 1
  fi
}

notary_output_is_transient() {
  local lower
  lower="$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')"
  case "${lower}" in
    *"timed out"*|*"timeout"*|*"nsurlerrordomain"*|*"connection reset"*|*"connection refused"*|*"could not connect"*|*"network"*|*"temporarily unavailable"*|*"service unavailable"*|*"internal server error"*|*"bad gateway"*|*"gateway timeout"*|*"http status 5"*|*" 500"*|*" 502"*|*" 503"*|*" 504"*|*"try again"*|*"broken pipe"*|*"eof"*|*"cloudkit"*|*"error 65"*|*"error -100"*)
      return 0
      ;;
  esac
  return 1
}

NOTARY_MAX_ATTEMPTS="${SONAR_NOTARY_MAX_ATTEMPTS:-4}"
NOTARY_DELAY="${SONAR_NOTARY_RETRY_DELAY:-10}"
if ! [[ "${NOTARY_MAX_ATTEMPTS}" =~ ^[0-9]+$ ]] || [[ "${NOTARY_MAX_ATTEMPTS}" -lt 1 ]]; then
  NOTARY_MAX_ATTEMPTS=4
fi
if ! [[ "${NOTARY_DELAY}" =~ ^[0-9]+$ ]]; then
  NOTARY_DELAY=10
fi

ATTEMPT=1
SUBMIT_EXIT=0
STATUS=""
SUBMISSION_ID=""
while true; do
  : > "${RESULT_JSON}"
  : > "${SUBMIT_ERR}"
  echo "==> Submitting ${TARGET} to Apple notary service (attempt ${ATTEMPT}/${NOTARY_MAX_ATTEMPTS}; this can take a few minutes)"
  set +e
  xcrun notarytool submit "${SUBMIT_PATH}" \
    --key "${SONAR_NOTARY_KEY_PATH}" \
    --key-id "${SONAR_NOTARY_KEY_ID}" \
    --issuer "${SONAR_NOTARY_ISSUER_ID}" \
    --wait \
    --output-format json > "${RESULT_JSON}" 2> "${SUBMIT_ERR}"
  SUBMIT_EXIT=$?
  set -e

  STATUS="$(json_field "${RESULT_JSON}" status 2>/dev/null || true)"
  SUBMISSION_ID="$(json_field "${RESULT_JSON}" id 2>/dev/null || true)"
  if [[ -s "${RESULT_JSON}" ]]; then
    cat "${RESULT_JSON}"
    echo
  fi
  if [[ -s "${SUBMIT_ERR}" ]]; then
    cat "${SUBMIT_ERR}" >&2
  fi

  if [[ ${SUBMIT_EXIT} -eq 0 && "${STATUS}" == "Accepted" ]]; then
    break
  fi

  # Real notarization rejections must fail immediately without retrying.
  if [[ "${STATUS}" == "Invalid" || "${STATUS}" == "Rejected" ]]; then
    break
  fi

  COMBINED_OUT="$(cat "${RESULT_JSON}" "${SUBMIT_ERR}" 2>/dev/null || true)"
  if [[ "${ATTEMPT}" -ge "${NOTARY_MAX_ATTEMPTS}" ]] || { [[ -n "${STATUS}" ]] && ! notary_output_is_transient "${COMBINED_OUT}"; } || { [[ -z "${STATUS}" && -n "${COMBINED_OUT}" ]] && ! notary_output_is_transient "${COMBINED_OUT}"; }; then
    break
  fi

  echo "==> Transient Apple notary error on attempt ${ATTEMPT}/${NOTARY_MAX_ATTEMPTS}; retrying after ${NOTARY_DELAY}s..." >&2
  if [[ "${NOTARY_DELAY}" -gt 0 ]]; then
    sleep "${NOTARY_DELAY}"
    NOTARY_DELAY=$((NOTARY_DELAY * 2))
    if [[ "${NOTARY_DELAY}" -gt 60 ]]; then
      NOTARY_DELAY=60
    fi
  fi
  ATTEMPT=$((ATTEMPT + 1))
done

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

STAPLER_MAX_ATTEMPTS="${SONAR_STAPLER_MAX_ATTEMPTS:-4}"
STAPLER_DELAY="${SONAR_STAPLER_RETRY_DELAY:-5}"
if ! [[ "${STAPLER_MAX_ATTEMPTS}" =~ ^[0-9]+$ ]] || [[ "${STAPLER_MAX_ATTEMPTS}" -lt 1 ]]; then
  STAPLER_MAX_ATTEMPTS=4
fi
if ! [[ "${STAPLER_DELAY}" =~ ^[0-9]+$ ]]; then
  STAPLER_DELAY=5
fi

echo "==> Stapling notarization ticket to ${TARGET}"
STAPLER_ATTEMPT=1
while true; do
  STAPLER_OUT=""
  STAPLER_EXIT=0
  set +e
  STAPLER_OUT="$(xcrun stapler staple "${TARGET}" 2>&1)"
  STAPLER_EXIT=$?
  set -e
  if [[ "${STAPLER_EXIT}" -eq 0 ]]; then
    [[ -z "${STAPLER_OUT}" ]] || printf '%s\n' "${STAPLER_OUT}"
    break
  fi
  if [[ "${STAPLER_ATTEMPT}" -ge "${STAPLER_MAX_ATTEMPTS}" ]] || ! notary_output_is_transient "${STAPLER_OUT}"; then
    [[ -z "${STAPLER_OUT}" ]] || printf '%s\n' "${STAPLER_OUT}" >&2
    exit "${STAPLER_EXIT}"
  fi
  printf '==> Transient stapler error (attempt %d/%d): %s\n' "${STAPLER_ATTEMPT}" "${STAPLER_MAX_ATTEMPTS}" "${STAPLER_OUT}" >&2
  if [[ "${STAPLER_DELAY}" -gt 0 ]]; then
    sleep "${STAPLER_DELAY}"
    STAPLER_DELAY=$((STAPLER_DELAY * 2))
    if [[ "${STAPLER_DELAY}" -gt 30 ]]; then
      STAPLER_DELAY=30
    fi
  fi
  STAPLER_ATTEMPT=$((STAPLER_ATTEMPT + 1))
done
xcrun stapler validate "${TARGET}"
echo "==> Notarization and stapling succeeded for ${TARGET}"

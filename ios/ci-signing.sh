#!/usr/bin/env bash
set -euo pipefail

# Installs the iOS signing assets for CI into a throwaway keychain.
# Usage: ios/ci-signing.sh setup|cleanup
#
# Required environment for setup:
#   SONAR_IOS_CERT_P12_B64        base64 of the Apple Distribution .p12
#   SONAR_IOS_CERT_PASSWORD       password of the .p12
#   SONAR_IOS_PROFILE_B64         base64 of the App Store .mobileprovision
#   SONAR_APPSTORE_CONNECT_KEY_P8_B64  base64 of the App Store Connect API .p8
# Optional:
#   SONAR_IOS_SIGNING_WORK_DIR    work directory (defaults to RUNNER_TEMP/sonar-ios-signing)
#   SONAR_IOS_PROFILE_FILE_NAME   installed profile file name (defaults to sonar-appstore.mobileprovision)

MODE="${1:-setup}"
WORK_DIR="${SONAR_IOS_SIGNING_WORK_DIR:-${RUNNER_TEMP:-/tmp}/sonar-ios-signing}"
KEYCHAIN="${WORK_DIR}/signing.keychain-db"
PROFILE_DIR="${HOME}/Library/MobileDevice/Provisioning Profiles"
PROFILE_FILE_NAME="${SONAR_IOS_PROFILE_FILE_NAME:-sonar-appstore.mobileprovision}"

cleanup() {
  if [[ -f "${WORK_DIR}/keychains.txt" ]]; then
    ORIGINAL="$(cat "${WORK_DIR}/keychains.txt")"
    # shellcheck disable=SC2086
    security list-keychains -d user -s ${ORIGINAL} >/dev/null 2>&1 || true
  fi
  security delete-keychain "${KEYCHAIN}" >/dev/null 2>&1 || true
  rm -f "${PROFILE_DIR}/${PROFILE_FILE_NAME}"
  rm -rf "${WORK_DIR}"
}

setup() {
  : "${SONAR_IOS_CERT_P12_B64:?SONAR_IOS_CERT_P12_B64 is required}"
  : "${SONAR_IOS_CERT_PASSWORD:?SONAR_IOS_CERT_PASSWORD is required}"
  : "${SONAR_IOS_PROFILE_B64:?SONAR_IOS_PROFILE_B64 is required}"
  : "${SONAR_APPSTORE_CONNECT_KEY_P8_B64:?SONAR_APPSTORE_CONNECT_KEY_P8_B64 is required}"

  umask 077
  rm -rf "${WORK_DIR}"
  mkdir -p "${WORK_DIR}/asc" "${PROFILE_DIR}"

  local keychain_password
  keychain_password="$(openssl rand -base64 24)"
  printf '%s' "${keychain_password}" > "${WORK_DIR}/keychain.pass"

  printf '%s' "${SONAR_IOS_CERT_P12_B64}" | openssl base64 -d -A > "${WORK_DIR}/distribution.p12"
  printf '%s' "${SONAR_IOS_PROFILE_B64}" | openssl base64 -d -A > "${PROFILE_DIR}/${PROFILE_FILE_NAME}"
  printf '%s' "${SONAR_APPSTORE_CONNECT_KEY_P8_B64}" | openssl base64 -d -A > "${WORK_DIR}/asc/AuthKey.p8"

  security list-keychains -d user | tr -d '"' > "${WORK_DIR}/keychains.txt"

  security create-keychain -p "${keychain_password}" "${KEYCHAIN}"
  security set-keychain-settings -lut 21600 "${KEYCHAIN}"
  security unlock-keychain -p "${keychain_password}" "${KEYCHAIN}"
  security import "${WORK_DIR}/distribution.p12" -k "${KEYCHAIN}" -P "${SONAR_IOS_CERT_PASSWORD}" -T /usr/bin/codesign -T /usr/bin/security -A

  # The App Store identity also needs the WWDR intermediate; Xcode ships it.
  local wwdr
  wwdr="$(find /Applications/Xcode.app/Contents -name 'AppleWWDRCA-2030.cer' -print -quit 2>/dev/null || true)"
  if [[ -n "${wwdr}" ]]; then
    security import "${wwdr}" -k "${KEYCHAIN}" -T /usr/bin/codesign -T /usr/bin/security >/dev/null
  fi

  security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "${keychain_password}" "${KEYCHAIN}" >/dev/null
  # shellcheck disable=SC2046
  security list-keychains -d user -s $(cat "${WORK_DIR}/keychains.txt") "${KEYCHAIN}"

  security find-identity -v -p codesigning "${KEYCHAIN}" | tail -5
}

case "${MODE}" in
  setup) setup ;;
  cleanup) cleanup ;;
  *) echo "usage: $0 setup|cleanup" >&2; exit 2 ;;
esac

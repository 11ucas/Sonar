#!/usr/bin/env bash
set -euo pipefail

# Prepares or tears down an ephemeral macOS code-signing keychain for CI.
# Usage:
#   ci-signing.sh setup    # imports signing cert from secrets, writes build env to $GITHUB_ENV
#   ci-signing.sh cleanup  # removes the temporary keychain and private key material
#
# Required secrets for setup:
#   SONAR_MACOS_CERT_P12_B64
#   SONAR_MACOS_CERT_PASSWORD
#   SONAR_MACOS_KEYCHAIN_PASSWORD
#   SONAR_MACOS_NOTARY_KEY_P8_B64
#   SONAR_MACOS_NOTARY_KEY_ID
#   SONAR_MACOS_NOTARY_ISSUER_ID
#
# Optional secret for macOS 26+ FSKit extension signing:
#   SONAR_MACOS_FSKIT_PROFILE_B64   Developer ID provisioning profile (base64) for
#                                   com.11ucas.sonar.mountfs with
#                                   com.apple.developer.fskit.fsmodule

MODE="${1:-}"

die() {
  echo "Error: $*" >&2
  exit 1
}

require_env() {
  local name="$1"
  if [[ -z "${!name:-}" ]]; then
    die "required environment variable ${name} is not set; configure the macOS signing secrets"
  fi
}

write_env() {
  local key="$1"
  local value="$2"
  if [[ -n "${GITHUB_ENV:-}" ]]; then
    printf '%s=%s\n' "${key}" "${value}" >> "${GITHUB_ENV}"
  else
    printf 'export %s=%q\n' "${key}" "${value}"
  fi
}

setup() {
  [[ "$(uname -s)" == "Darwin" ]] || die "macOS signing setup is only supported on macOS"

  local var
  for var in SONAR_MACOS_CERT_P12_B64 SONAR_MACOS_CERT_PASSWORD SONAR_MACOS_KEYCHAIN_PASSWORD \
    SONAR_MACOS_NOTARY_KEY_P8_B64 SONAR_MACOS_NOTARY_KEY_ID SONAR_MACOS_NOTARY_ISSUER_ID; do
    require_env "${var}"
  done

  umask 077
  local tmp_root="${RUNNER_TEMP:-${TMPDIR:-/tmp}}"
  tmp_root="${tmp_root%/}"
  local work_dir
  work_dir="$(mktemp -d "${tmp_root}/sonar-macos-signing.XXXXXX")"
  local keychain_path="${work_dir}/sonar-signing.keychain-db"
  local cert_p12="${work_dir}/identity.p12"
  local notary_key="${work_dir}/AuthKey_${SONAR_MACOS_NOTARY_KEY_ID}.p8"
  local fskit_profile="${work_dir}/SonarFSKit.provisionprofile"

  echo "==> Creating ephemeral code-signing keychain"
  security create-keychain -p "${SONAR_MACOS_KEYCHAIN_PASSWORD}" "${keychain_path}"
  security set-keychain-settings -lut 21600 "${keychain_path}"
  security unlock-keychain -p "${SONAR_MACOS_KEYCHAIN_PASSWORD}" "${keychain_path}"

  # Keep the runner's existing user keychains available after the temporary one.
  local original_keychains
  original_keychains=()
  local line
  while IFS= read -r line; do
    line="${line#"${line%%[![:space:]]*}"}"
    line="${line%\"}"
    line="${line#\"}"
    if [[ -n "${line}" ]]; then
      original_keychains+=("${line}")
    fi
  done < <(security list-keychains -d user)
  security list-keychains -d user -s "${keychain_path}" "${original_keychains[@]}"

  echo "==> Importing Developer ID Application certificate"
  printf '%s' "${SONAR_MACOS_CERT_P12_B64}" | openssl base64 -d -A > "${cert_p12}"
  security import "${cert_p12}" -k "${keychain_path}" -P "${SONAR_MACOS_CERT_PASSWORD}" \
    -T /usr/bin/codesign -T /usr/bin/security >/dev/null
  rm -f "${cert_p12}"

  local script_dir intermediate_cert login_keychain
  script_dir="$(cd "$(dirname "$0")" && pwd)"
  intermediate_cert="${script_dir}/DeveloperIDG2CA.pem"
  login_keychain="${HOME}/Library/Keychains/login.keychain-db"
  if [[ -f "${intermediate_cert}" ]]; then
    echo "==> Importing Developer ID G2 intermediate certificate"
    security import "${intermediate_cert}" -k "${keychain_path}" >/dev/null 2>&1 || true
    # Trust evaluation can miss an intermediate that only exists in a brand-new
    # keychain; keep a persistent copy in the login keychain as well.
    security import "${intermediate_cert}" -k "${login_keychain}" >/dev/null 2>&1 || true
  fi

  security set-key-partition-list -S apple-tool:,apple:,codesign: -s \
    -k "${SONAR_MACOS_KEYCHAIN_PASSWORD}" "${keychain_path}" >/dev/null

  local identity
  identity="$(security find-identity -v -p codesigning "${keychain_path}" \
    | sed -n 's/.*"\(Developer ID Application:.*\)"$/\1/p' | head -n 1)"
  if [[ -z "${identity}" ]]; then
    die "no valid Developer ID Application identity found after importing the certificate"
  fi
  echo "==> Using signing identity: ${identity}"

  echo "==> Writing App Store Connect API key for notarization"
  printf '%s' "${SONAR_MACOS_NOTARY_KEY_P8_B64}" | openssl base64 -d -A > "${notary_key}"
  chmod 600 "${notary_key}"

  write_env SONAR_CODESIGN_IDENTITY "${identity}"
  write_env SONAR_SIGNING_MODE "release"
  write_env SONAR_NOTARY_KEY_PATH "${notary_key}"
  write_env SONAR_NOTARY_KEY_ID "${SONAR_MACOS_NOTARY_KEY_ID}"
  write_env SONAR_NOTARY_ISSUER_ID "${SONAR_MACOS_NOTARY_ISSUER_ID}"

  if [[ -n "${SONAR_MACOS_FSKIT_PROFILE_B64:-}" ]]; then
    echo "==> Decoding macOS FSKit provisioning profile"
    printf '%s' "${SONAR_MACOS_FSKIT_PROFILE_B64}" | openssl base64 -d -A > "${fskit_profile}"
    chmod 600 "${fskit_profile}"
    if [[ ! -s "${fskit_profile}" ]]; then
      die "SONAR_MACOS_FSKIT_PROFILE_B64 decoded to an empty profile"
    fi
    write_env SONAR_FSKIT_PROVISIONING_PROFILE "${fskit_profile}"
  fi

  write_env SONAR_SIGNING_WORK_DIR "${work_dir}"
  write_env SONAR_SIGNING_KEYCHAIN_PATH "${keychain_path}"
}

cleanup() {
  if [[ -z "${SONAR_SIGNING_WORK_DIR:-}" && -z "${SONAR_SIGNING_KEYCHAIN_PATH:-}" ]]; then
    echo "==> No macOS signing workspace to clean up"
    return 0
  fi
  echo "==> Cleaning up macOS signing workspace"
  if [[ -n "${SONAR_SIGNING_KEYCHAIN_PATH:-}" ]]; then
    security delete-keychain "${SONAR_SIGNING_KEYCHAIN_PATH}" >/dev/null 2>&1 || true
    rm -f "${SONAR_SIGNING_KEYCHAIN_PATH}" 2>/dev/null || true
  fi
  if [[ -n "${SONAR_SIGNING_WORK_DIR:-}" && -d "${SONAR_SIGNING_WORK_DIR}" ]]; then
    rm -rf "${SONAR_SIGNING_WORK_DIR}"
  fi
}

case "${MODE}" in
  setup) setup ;;
  cleanup) cleanup ;;
  *) die "usage: $0 setup|cleanup" ;;
esac

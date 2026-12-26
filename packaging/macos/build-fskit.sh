#!/usr/bin/env bash
set -euo pipefail

# Builds the macOS 26+ FSKit file system extension and embeds it in Sonar.app.
# Usage: build-fskit.sh <app-dir> <go-arch> <version>
#
# Requires macOS with an Xcode toolchain providing the macOS 26+ SDK / FSKit
# framework. On older SDKs or non-macOS hosts the extension is skipped unless
# SONAR_REQUIRE_FSKIT=1, which makes a missing FSKit toolchain a hard error.

APP_DIR="${1:?usage: build-fskit.sh <app-dir> <go-arch> <version>}"
ARCH="${2:-arm64}"
VERSION="${3:-0.3.0}"

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"

skip_or_fail() {
  echo "==> WARNING: $1" >&2
  if [[ "${SONAR_REQUIRE_FSKIT:-0}" == "1" ]]; then
    echo "Error: SONAR_REQUIRE_FSKIT=1 requires the macOS 26+ SDK with FSKit." >&2
    exit 1
  fi
  echo "==> Skipping SonarFSKit.appex (macOS 26+ mount will report FSKit unavailable)."
  exit 0
}

if [[ "$(uname -s)" != "Darwin" ]]; then
  skip_or_fail "FSKit extension can only be built on macOS."
fi

SDK_PATH="$(xcrun --sdk macosx --show-sdk-path 2>/dev/null || true)"
SDK_VERSION="$(xcrun --sdk macosx --show-sdk-version 2>/dev/null || true)"
SDK_MAJOR="${SDK_VERSION%%.*}"
if [[ -z "${SDK_PATH}" || -z "${SDK_MAJOR}" || ! "${SDK_MAJOR}" =~ ^[0-9]+$ || "${SDK_MAJOR}" -lt 26 || ! -f "${SDK_PATH}/System/Library/Frameworks/FSKit.framework/Headers/FSKit.h" ]]; then
  skip_or_fail "macOS 26+ SDK with FSKit.framework is required (found SDK '${SDK_VERSION:-unknown}')."
fi

if ! xcrun --sdk macosx --find swiftc >/dev/null 2>&1; then
  skip_or_fail "swiftc is required to build the FSKit extension."
fi

case "${ARCH}" in
  arm64) SWIFT_ARCH="arm64" ;;
  amd64|x86_64) SWIFT_ARCH="x86_64" ;;
  *) echo "Error: unsupported macOS architecture '${ARCH}' for FSKit extension." >&2; exit 1 ;;
esac

APPEX_DIR="${APP_DIR}/Contents/PlugIns/SonarFSKit.appex"
rm -rf "${APPEX_DIR}"
mkdir -p "${APPEX_DIR}/Contents/MacOS"

echo "==> Building SonarFSKit.appex (${SWIFT_ARCH}, macOS 26.0+ SDK ${SDK_VERSION})..."
# ExtensionKit app extensions enter through Foundation's NSExtensionMain even
# when Swift provides a @main UnaryFileSystemExtension type.
xcrun --sdk macosx swiftc \
  -parse-as-library \
  -swift-version 5 \
  -O \
  -whole-module-optimization \
  -target "${SWIFT_ARCH}-apple-macos26.0" \
  -sdk "${SDK_PATH}" \
  -module-name SonarFSKit \
  -framework FSKit \
  -framework ExtensionFoundation \
  -Xlinker -e -Xlinker _NSExtensionMain \
  -o "${APPEX_DIR}/Contents/MacOS/SonarFSKit" \
  "${ROOT_DIR}/packaging/macos/fskit/SonarFSKit.swift"
chmod 0755 "${APPEX_DIR}/Contents/MacOS/SonarFSKit"

sed "s/__VERSION__/${VERSION}/g" "${ROOT_DIR}/packaging/macos/fskit/Info.plist.tmpl" \
  > "${APPEX_DIR}/Contents/Info.plist"

if [[ -n "${SONAR_FSKIT_PROVISIONING_PROFILE:-}" ]]; then
  PROFILE_PATH="${SONAR_FSKIT_PROVISIONING_PROFILE}"
  if [[ ! -f "${PROFILE_PATH}" ]]; then
    echo "Error: SONAR_FSKIT_PROVISIONING_PROFILE not found: ${PROFILE_PATH}" >&2
    exit 1
  fi
  cp "${PROFILE_PATH}" "${APPEX_DIR}/Contents/embedded.provisionprofile"
  chmod 0644 "${APPEX_DIR}/Contents/embedded.provisionprofile"
  echo "==> Embedded FSKit provisioning profile into SonarFSKit.appex"
fi

echo "==> Building sonar-fskit-probe (${SWIFT_ARCH})..."
PROBE_BIN="${APP_DIR}/Contents/MacOS/sonar-fskit-probe"
xcrun --sdk macosx swiftc \
  -swift-version 5 \
  -O \
  -whole-module-optimization \
  -target "${SWIFT_ARCH}-apple-macos26.0" \
  -sdk "${SDK_PATH}" \
  -module-name SonarFSKitProbe \
  -framework FSKit \
  -framework Foundation \
  -o "${PROBE_BIN}" \
  "${ROOT_DIR}/packaging/macos/fskit/SonarFSKitProbe.swift"
chmod 0755 "${PROBE_BIN}"

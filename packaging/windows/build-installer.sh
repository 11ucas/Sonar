#!/usr/bin/env bash
set -euo pipefail

# Builds the traditional Windows NSIS installer for Sonar.
# Requires makensis (Windows NSIS; on macOS install with: brew install nsis,
# on Ubuntu: sudo apt-get install nsis). Works as a cross-build from macOS/Linux.
# Usage: ./packaging/windows/build-installer.sh [amd64|arm64] [version]

ARCH="${1:-amd64}"
VERSION="${2:-0.3.0}"

case "${ARCH}" in
  amd64|arm64) ;;
  *)
    echo "Unsupported Windows arch: ${ARCH} (expected amd64|arm64)" >&2
    exit 1
    ;;
esac

if ! command -v makensis >/dev/null 2>&1; then
  echo "makensis is required to build the Windows installer (macOS: brew install nsis; Ubuntu: sudo apt-get install nsis)" >&2
  exit 1
fi

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
DIST_DIR="${SONAR_DIST_DIR:-${ROOT_DIR}/dist}"
STAGE="${DIST_DIR}/windows-${ARCH}-installer-stage"
OUTPUT="${DIST_DIR}/Sonar-${VERSION}-windows-${ARCH}-setup.exe"
ICON="${ROOT_DIR}/packaging/icon.ico"

if [[ ! -f "${ICON}" ]]; then
  echo "Missing ${ICON}; run: CGO_ENABLED=0 go run ./packaging/render-ico.go" >&2
  exit 1
fi

NUMERIC_VERSION="$(printf '%s' "${VERSION}" | sed -E 's/^[vV]?([0-9]+)\.([0-9]+)\.([0-9]+).*/\1.\2.\3.0/')"
if [[ ! "${NUMERIC_VERSION}" =~ ^[0-9]+\.[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  NUMERIC_VERSION="0.0.0.0"
fi

rm -rf "${STAGE}"
mkdir -p "${STAGE}"

if [[ -n "${SONAR_WINDOWS_BINARIES_DIR:-}" ]]; then
  for name in sonar.exe sonar-cli.exe sonar-mount.exe; do
    if [[ ! -f "${SONAR_WINDOWS_BINARIES_DIR}/${name}" ]]; then
      echo "Missing prebuilt binary: ${SONAR_WINDOWS_BINARIES_DIR}/${name}" >&2
      exit 1
    fi
    cp "${SONAR_WINDOWS_BINARIES_DIR}/${name}" "${STAGE}/${name}"
  done
else
  "${ROOT_DIR}/packaging/windows/build-binaries.sh" "${ARCH}" "${VERSION}" "${STAGE}"
fi
cp "${ROOT_DIR}/README.md" "${STAGE}/README.md"
cp "${ROOT_DIR}/LICENSE" "${STAGE}/LICENSE"
cp "${ICON}" "${STAGE}/sonar.ico"

rm -f "${OUTPUT}"
echo "==> Building Windows installer ${OUTPUT}"
makensis -V2 \
  -DVERSION="${VERSION}" \
  -DARCH="${ARCH}" \
  -DNUMERIC_VERSION="${NUMERIC_VERSION}" \
  -DSTAGE_DIR="${STAGE}" \
  -DICON_FILE="${ICON}" \
  -DOUTFILE="${OUTPUT}" \
  "${ROOT_DIR}/packaging/windows/installer.nsi"

if [[ ! -f "${OUTPUT}" ]]; then
  echo "Installer output was not created: ${OUTPUT}" >&2
  exit 1
fi

rm -rf "${STAGE}"
echo "==> Packaged ${OUTPUT}"

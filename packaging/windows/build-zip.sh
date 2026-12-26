#!/usr/bin/env bash
set -euo pipefail

# Builds a portable Windows ZIP archive containing sonar.exe (GUI, no console),
# sonar-cli.exe (console CLI), sonar-mount.exe (mount helper), README.md, LICENSE, and sonar.ico.
# Usage: ./packaging/windows/build-zip.sh [amd64|arm64] [version]

ARCH="${1:-amd64}"
VERSION="${2:-0.3.0}"

case "${ARCH}" in
  amd64|arm64) ;;
  *)
    echo "Unsupported Windows arch: ${ARCH} (expected amd64|arm64)" >&2
    exit 1
    ;;
esac

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
DIST_DIR="${SONAR_DIST_DIR:-${ROOT_DIR}/dist}"
STAGE_NAME="Sonar-${VERSION}-windows-${ARCH}"
STAGE="${DIST_DIR}/${STAGE_NAME}"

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
cp "${ROOT_DIR}/packaging/icon.ico" "${STAGE}/sonar.ico"

ARCHIVE="${DIST_DIR}/${STAGE_NAME}.zip"
rm -f "${ARCHIVE}"

if command -v zip >/dev/null 2>&1; then
  (
    cd "${DIST_DIR}"
    zip -qr "${ARCHIVE}" "${STAGE_NAME}"
  )
else
  python3 - "${DIST_DIR}" "${STAGE_NAME}" "${ARCHIVE}" <<'PY'
import os
import sys
import zipfile

dist_dir, stage_name, archive_path = sys.argv[1], sys.argv[2], sys.argv[3]
stage_dir = os.path.join(dist_dir, stage_name)
with zipfile.ZipFile(archive_path, "w", compression=zipfile.ZIP_DEFLATED) as zf:
    for root, _, files in os.walk(stage_dir):
        for name in sorted(files):
            full = os.path.join(root, name)
            rel = os.path.relpath(full, dist_dir)
            zf.write(full, rel)
PY
fi

rm -rf "${STAGE}"
echo "==> Packaged ${ARCHIVE}"

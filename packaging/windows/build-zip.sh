#!/usr/bin/env bash
set -euo pipefail

# Builds a portable Windows ZIP archive containing sonar.exe and README.md.
# Usage: ./packaging/windows/build-zip.sh [amd64|arm64] [version]

ARCH="${1:-amd64}"
VERSION="${2:-0.3.0}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo none)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

case "${ARCH}" in
  amd64|arm64) ;;
  *)
    echo "Unsupported Windows arch: ${ARCH} (expected amd64|arm64)" >&2
    exit 1
    ;;
esac

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
STAGE_NAME="Sonar-${VERSION}-windows-${ARCH}"
STAGE="${ROOT_DIR}/dist/${STAGE_NAME}"

rm -rf "${STAGE}"
mkdir -p "${STAGE}"

echo "==> Building Sonar binary for windows/${ARCH} (CGO_ENABLED=0)..."
(
  cd "${ROOT_DIR}"
  GOOS=windows GOARCH="${ARCH}" CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="-s -w -X github.com/11ucas/sonar/internal/version.Version=${VERSION} -X github.com/11ucas/sonar/internal/version.Commit=${COMMIT} -X github.com/11ucas/sonar/internal/version.BuildDate=${BUILD_DATE}" \
    -o "${STAGE}/sonar.exe" \
    ./cmd/sonar
)

cp "${ROOT_DIR}/README.md" "${STAGE}/README.md"

ARCHIVE="${ROOT_DIR}/dist/${STAGE_NAME}.zip"
rm -f "${ARCHIVE}"

if command -v zip >/dev/null 2>&1; then
  (
    cd "${ROOT_DIR}/dist"
    zip -qr "${ARCHIVE}" "${STAGE_NAME}"
  )
else
  python3 - "${ROOT_DIR}/dist" "${STAGE_NAME}" "${ARCHIVE}" <<'PY'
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

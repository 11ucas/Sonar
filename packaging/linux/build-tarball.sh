#!/usr/bin/env bash
set -euo pipefail

# Builds a distributable Linux tarball containing sonar binary, .desktop entry, icon, systemd unit, and install script.
# Usage: ./packaging/linux/build-tarball.sh [amd64|arm64] [version]

ARCH="${1:-amd64}"
VERSION="${2:-0.3.0}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo none)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
# shellcheck disable=SC1091
source "${ROOT_DIR}/packaging/go-build-flags.env"
STAGE="${ROOT_DIR}/dist/sonar-${VERSION}-linux-${ARCH}"

rm -rf "${STAGE}"
mkdir -p "${STAGE}/bin" "${STAGE}/packaging/linux"

echo "==> Building Sonar binary for linux/${ARCH} (CGO_ENABLED=0)..."
(
  cd "${ROOT_DIR}"
  GOOS=linux GOARCH="${ARCH}" CGO_ENABLED=0 go build \
    ${SONAR_GO_GCFLAGS} \
    -trimpath \
    -ldflags="-s -w -X github.com/11ucas/sonar/internal/version.Version=${VERSION} -X github.com/11ucas/sonar/internal/version.Commit=${COMMIT} -X github.com/11ucas/sonar/internal/version.BuildDate=${BUILD_DATE}" \
    -o "${STAGE}/bin/sonar" \
    ./cmd/sonar
)
chmod +x "${STAGE}/bin/sonar"

cp "${ROOT_DIR}/packaging/icon.svg" "${STAGE}/packaging/icon.svg"
cp "${ROOT_DIR}/packaging/linux/sonar.desktop" "${STAGE}/packaging/linux/"
cp "${ROOT_DIR}/packaging/linux/sonar-daemon.service" "${STAGE}/packaging/linux/"
cp "${ROOT_DIR}/packaging/linux/install.sh" "${STAGE}/packaging/linux/"
cp "${ROOT_DIR}/README.md" "${STAGE}/"

ARCHIVE="${ROOT_DIR}/dist/sonar-${VERSION}-linux-${ARCH}.tar.gz"
COPYFILE_DISABLE=1 tar -C "${ROOT_DIR}/dist" -czf "${ARCHIVE}" "sonar-${VERSION}-linux-${ARCH}"
rm -rf "${STAGE}"
echo "==> Packaged ${ARCHIVE}"

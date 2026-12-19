#!/usr/bin/env bash
set -euo pipefail

# Builds the Windows GUI binary (sonar.exe, GUI subsystem, no console window)
# and the console CLI binary (sonar-cli.exe) for a release package.
# Usage: ./packaging/windows/build-binaries.sh <amd64|arm64> <version> <out-dir>

ARCH="${1:-amd64}"
VERSION="${2:-0.3.0}"
OUT_DIR="${3:?output directory is required}"

case "${ARCH}" in
  amd64|arm64) ;;
  *)
    echo "Unsupported Windows arch: ${ARCH} (expected amd64|arm64)" >&2
    exit 1
    ;;
esac

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
COMMIT="$(git -C "${ROOT_DIR}" rev-parse --short HEAD 2>/dev/null || echo none)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
LDFLAGS="-s -w -X github.com/11ucas/sonar/internal/version.Version=${VERSION} -X github.com/11ucas/sonar/internal/version.Commit=${COMMIT} -X github.com/11ucas/sonar/internal/version.BuildDate=${BUILD_DATE}"

mkdir -p "${OUT_DIR}"

echo "==> Building Sonar GUI binary for windows/${ARCH} (GUI subsystem, CGO_ENABLED=0)..."
(
  cd "${ROOT_DIR}"
  GOOS=windows GOARCH="${ARCH}" CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="${LDFLAGS} -H=windowsgui" \
    -o "${OUT_DIR}/sonar.exe" \
    ./cmd/sonar
)

echo "==> Building Sonar CLI binary for windows/${ARCH} (console subsystem, CGO_ENABLED=0)..."
(
  cd "${ROOT_DIR}"
  GOOS=windows GOARCH="${ARCH}" CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="${LDFLAGS}" \
    -o "${OUT_DIR}/sonar-cli.exe" \
    ./cmd/sonar
)

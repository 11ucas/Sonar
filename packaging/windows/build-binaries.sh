#!/usr/bin/env bash
set -euo pipefail

# Builds the Windows GUI binary (sonar.exe, GUI subsystem, no console window)
# and the console CLI binary (sonar-cli.exe) for a release package, embedding
# the application icon, manifest, and Windows version metadata.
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
SYSO="${ROOT_DIR}/cmd/sonar/rsrc_windows_${ARCH}.syso"

cleanup() {
  rm -f "${SYSO}"
}
trap cleanup EXIT

mkdir -p "${OUT_DIR}"

build_windows_binary() {
  local out_name="$1"
  local manifest="$2"
  local description="$3"
  local extra_ldflags="${4:-}"

  echo "==> Generating Windows resources for ${out_name} (${ARCH})..."
  (
    cd "${ROOT_DIR}"
    CGO_ENABLED=0 go tool go-winres simply \
      --arch "${ARCH}" \
      --out "${ROOT_DIR}/cmd/sonar/rsrc" \
      --manifest "${manifest}" \
      --icon "${ROOT_DIR}/packaging/icon.ico" \
      --product-name "Sonar" \
      --product-version "${VERSION}" \
      --file-version "${VERSION}" \
      --copyright "Apache License 2.0" \
      --file-description "${description}" \
      --original-filename "${out_name}"
  )
  if [[ ! -f "${SYSO}" ]]; then
    echo "Windows resource object was not created: ${SYSO}" >&2
    exit 1
  fi

  echo "==> Building ${out_name} for windows/${ARCH} (CGO_ENABLED=0)..."
  (
    cd "${ROOT_DIR}"
    GOOS=windows GOARCH="${ARCH}" CGO_ENABLED=0 go build \
      -trimpath \
      -ldflags="${LDFLAGS}${extra_ldflags}" \
      -o "${OUT_DIR}/${out_name}" \
      ./cmd/sonar
  )
  rm -f "${SYSO}"
}

build_windows_binary "sonar.exe" "gui" "Sonar File Manager" " -H=windowsgui"
build_windows_binary "sonar-cli.exe" "cli" "Sonar Command Line"

#!/usr/bin/env bash
set -euo pipefail

# Builds the Windows GUI binary (sonar.exe, GUI subsystem, no console window),
# the console CLI binary (sonar-cli.exe) and the mount helper (sonar-mount.exe)
# for a release package, embedding the application icon, manifest, and Windows
# version metadata.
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
# shellcheck disable=SC1091
source "${ROOT_DIR}/packaging/go-build-flags.env"
COMMIT="$(git -C "${ROOT_DIR}" rev-parse --short HEAD 2>/dev/null || echo none)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
LDFLAGS="-s -w -X github.com/11ucas/sonar/internal/version.Version=${VERSION} -X github.com/11ucas/sonar/internal/version.Commit=${COMMIT} -X github.com/11ucas/sonar/internal/version.BuildDate=${BUILD_DATE}"
GEN_PKGS=()

cleanup() {
  local pkg
  for pkg in "${GEN_PKGS[@]+"${GEN_PKGS[@]}"}"; do
    rm -f "${ROOT_DIR}/${pkg}/rsrc_windows_${ARCH}.syso"
  done
}
trap cleanup EXIT

mkdir -p "${OUT_DIR}"

build_windows_binary() {
  local out_name="$1"
  local manifest="$2"
  local description="$3"
  local extra_ldflags="${4:-}"
  local package_dir="${5:-cmd/sonar}"
  local syso="${ROOT_DIR}/${package_dir}/rsrc_windows_${ARCH}.syso"

  echo "==> Generating Windows resources for ${out_name} (${ARCH})..."
  GEN_PKGS+=("${package_dir}")
  (
    cd "${ROOT_DIR}"
    CGO_ENABLED=0 go tool go-winres simply \
      --arch "${ARCH}" \
      --out "${ROOT_DIR}/${package_dir}/rsrc" \
      --manifest "${manifest}" \
      --icon "${ROOT_DIR}/packaging/icon.ico" \
      --product-name "Sonar" \
      --product-version "${VERSION}" \
      --file-version "${VERSION}" \
      --copyright "Apache License 2.0" \
      --file-description "${description}" \
      --original-filename "${out_name}"
  )
  if [[ ! -f "${syso}" ]]; then
    echo "Windows resource object was not created: ${syso}" >&2
    exit 1
  fi

  echo "==> Building ${out_name} for windows/${ARCH} (CGO_ENABLED=0)..."
  (
    cd "${ROOT_DIR}"
    GOOS=windows GOARCH="${ARCH}" CGO_ENABLED=0 go build \
    ${SONAR_GO_GCFLAGS} \
      -trimpath \
      -ldflags="${LDFLAGS}${extra_ldflags}" \
      -o "${OUT_DIR}/${out_name}" \
      "./${package_dir}"
  )
  rm -f "${syso}"
}

build_windows_binary "sonar.exe" "gui" "Sonar File Manager" " -H=windowsgui"
build_windows_binary "sonar-cli.exe" "cli" "Sonar Command Line"
build_windows_binary "sonar-mount.exe" "cli" "Sonar Mount Helper" "" "cmd/sonar-mount"

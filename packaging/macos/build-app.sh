#!/usr/bin/env bash
set -euo pipefail

# Builds a self-contained macOS Sonar.app bundle (works on both macOS and Linux via zero-CGO cross-compile).
# Usage: ./packaging/macos/build-app.sh [arm64|amd64] [version]

ARCH="${1:-arm64}"
VERSION="${2:-0.3.0}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo none)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
OUT_DIR="${ROOT_DIR}/dist/macos-${ARCH}"
APP_DIR="${OUT_DIR}/Sonar.app"

rm -rf "${APP_DIR}"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"

echo "==> Building Sonar binary for darwin/${ARCH} (CGO_ENABLED=0)..."
(
  cd "${ROOT_DIR}"
  GOOS=darwin GOARCH="${ARCH}" CGO_ENABLED=0 go build \
    -trimpath \
    -ldflags="-s -w -X github.com/11ucas/sonar/internal/version.Version=${VERSION} -X github.com/11ucas/sonar/internal/version.Commit=${COMMIT} -X github.com/11ucas/sonar/internal/version.BuildDate=${BUILD_DATE}" \
    -o "${APP_DIR}/Contents/MacOS/sonar" \
    ./cmd/sonar
)
chmod +x "${APP_DIR}/Contents/MacOS/sonar"

sed "s/__VERSION__/${VERSION}/g" "${ROOT_DIR}/packaging/macos/Info.plist.tmpl" \
  > "${APP_DIR}/Contents/Info.plist"

cp "${ROOT_DIR}/packaging/macos/com.11ucas.sonar.daemon.plist" "${OUT_DIR}/"

# Generate monochrome rounded macOS AppIcon PNG (and .icns when iconutil is present on macOS).
if [[ -f "${ROOT_DIR}/packaging/icon.svg" ]]; then
  cp "${ROOT_DIR}/packaging/icon.svg" "${APP_DIR}/Contents/Resources/AppIcon.svg"
fi

if [[ "$(uname -s)" == "Darwin" ]] && command -v iconutil >/dev/null 2>&1 && command -v sips >/dev/null 2>&1; then
  ICONSET="${OUT_DIR}/AppIcon.iconset"
  mkdir -p "${ICONSET}"
  # If a 1024x1024 PNG exists, generate full Apple .icns
  if [[ -f "${ROOT_DIR}/packaging/icon-1024.png" ]]; then
    for sz in 16 32 128 256 512; do
      sips -z "${sz}" "${sz}" "${ROOT_DIR}/packaging/icon-1024.png" --out "${ICONSET}/icon_${sz}x${sz}.png" >/dev/null
      dbl=$((sz * 2))
      sips -z "${dbl}" "${dbl}" "${ROOT_DIR}/packaging/icon-1024.png" --out "${ICONSET}/icon_${sz}x${sz}@2x.png" >/dev/null
    done
    iconutil -c icns "${ICONSET}" -o "${APP_DIR}/Contents/Resources/AppIcon.icns"
    rm -rf "${ICONSET}"
  fi
fi

ARCHIVE="${ROOT_DIR}/dist/Sonar-${VERSION}-darwin-${ARCH}.app.tar.gz"
tar -C "${OUT_DIR}" -czf "${ARCHIVE}" Sonar.app com.11ucas.sonar.daemon.plist
echo "==> Packaged ${ARCHIVE}"

# Optionally build a .dmg when running natively on macOS.
if [[ "$(uname -s)" == "Darwin" ]] && command -v hdiutil >/dev/null 2>&1; then
  DMG="${ROOT_DIR}/dist/Sonar-${VERSION}-darwin-${ARCH}.dmg"
  rm -f "${DMG}"
  hdiutil create -volname "Sonar" -srcfolder "${APP_DIR}" -ov -format UDZO "${DMG}" >/dev/null
  echo "==> Packaged ${DMG}"
fi

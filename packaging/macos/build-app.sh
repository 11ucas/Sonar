#!/usr/bin/env bash
set -euo pipefail

# Builds a clean, self-contained macOS Sonar.app bundle, .zip archive, and (on macOS) signed .dmg installer.
# Usage: ./packaging/macos/build-app.sh [arm64|amd64] [version]

ARCH="${1:-arm64}"
VERSION="${2:-0.3.0}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo none)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
OUT_DIR="${ROOT_DIR}/dist/macos-${ARCH}"
APP_DIR="${OUT_DIR}/Sonar.app"

rm -rf "${OUT_DIR}"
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
chmod 0755 "${APP_DIR}/Contents/MacOS/sonar"

sed "s/__VERSION__/${VERSION}/g" "${ROOT_DIR}/packaging/macos/Info.plist.tmpl" \
  > "${APP_DIR}/Contents/Info.plist"

# Keep LaunchAgent template inside the bundle so archives never have multiple top-level items.
cp "${ROOT_DIR}/packaging/macos/com.11ucas.sonar.daemon.plist" "${APP_DIR}/Contents/Resources/"

if [[ -f "${ROOT_DIR}/packaging/icon.svg" ]]; then
  cp "${ROOT_DIR}/packaging/icon.svg" "${APP_DIR}/Contents/Resources/AppIcon.svg"
fi

if [[ "$(uname -s)" == "Darwin" ]]; then
  # Generate native Apple .icns iconset from packaging/icon-1024.png.
  if [[ -f "${ROOT_DIR}/packaging/icon-1024.png" ]] && command -v iconutil >/dev/null 2>&1 && command -v sips >/dev/null 2>&1; then
    echo "==> Generating AppIcon.icns..."
    ICONSET="${OUT_DIR}/AppIcon.iconset"
    mkdir -p "${ICONSET}"
    for sz in 16 32 128 256 512; do
      dbl=$((sz * 2))
      sips -z "${sz}" "${sz}" "${ROOT_DIR}/packaging/icon-1024.png" --out "${ICONSET}/icon_${sz}x${sz}.png" >/dev/null
      sips -z "${dbl}" "${dbl}" "${ROOT_DIR}/packaging/icon-1024.png" --out "${ICONSET}/icon_${sz}x${sz}@2x.png" >/dev/null
    done
    iconutil -c icns "${ICONSET}" -o "${APP_DIR}/Contents/Resources/AppIcon.icns"
    rm -rf "${ICONSET}"
  fi

  # Strip any stray extended attributes and apply a clean ad-hoc bundle signature.
  xattr -cr "${APP_DIR}" 2>/dev/null || true
  echo "==> Applying ad-hoc codesign to Sonar.app..."
  codesign --force --deep --sign - "${APP_DIR}"
  codesign --verify --deep --strict --verbose=2 "${APP_DIR}"

  # Package a clean .zip containing ONLY Sonar.app at top level (preserving signatures & metadata).
  ZIP_PATH="${ROOT_DIR}/dist/Sonar-${VERSION}-darwin-${ARCH}.zip"
  rm -f "${ZIP_PATH}"
  ditto -c -k --sequesterRsrc --keepParent "${APP_DIR}" "${ZIP_PATH}"
  echo "==> Packaged ${ZIP_PATH}"

  # Package a drag-to-Applications .dmg image.
  DMG_STAGE="${OUT_DIR}/dmg-root"
  rm -rf "${DMG_STAGE}"
  mkdir -p "${DMG_STAGE}"
  ditto "${APP_DIR}" "${DMG_STAGE}/Sonar.app"
  ln -s /Applications "${DMG_STAGE}/Applications"

  DMG_PATH="${ROOT_DIR}/dist/Sonar-${VERSION}-darwin-${ARCH}.dmg"
  rm -f "${DMG_PATH}"
  hdiutil create -volname "Sonar" -srcfolder "${DMG_STAGE}" -ov -format UDZO "${DMG_PATH}" >/dev/null
  hdiutil verify "${DMG_PATH}" >/dev/null
  rm -rf "${DMG_STAGE}"
  echo "==> Packaged ${DMG_PATH}"
else
  # Cross-packaging fallback on Linux: produce a clean single-root Sonar.app .zip with executable bits preserved.
  ZIP_PATH="${ROOT_DIR}/dist/Sonar-${VERSION}-darwin-${ARCH}.zip"
  rm -f "${ZIP_PATH}"
  if command -v zip >/dev/null 2>&1; then
    (cd "${OUT_DIR}" && zip -ryq "${ZIP_PATH}" Sonar.app)
  else
    python3 - "${OUT_DIR}" "${ZIP_PATH}" <<'PY'
import os, stat, sys, zipfile

out_dir, zip_path = sys.argv[1], sys.argv[2]
app_root = os.path.join(out_dir, "Sonar.app")
with zipfile.ZipFile(zip_path, "w", compression=zipfile.ZIP_DEFLATED) as zf:
    for root, dirs, files in os.walk(app_root):
        dirs.sort()
        files.sort()
        rel_dir = os.path.relpath(root, out_dir)
        zi_dir = zipfile.ZipInfo(rel_dir + "/")
        zi_dir.external_attr = (stat.S_IFDIR | 0o755) << 16
        zf.writestr(zi_dir, "")
        for name in files:
            full = os.path.join(root, name)
            rel = os.path.relpath(full, out_dir)
            st = os.stat(full)
            mode = stat.S_IMODE(st.st_mode)
            zi = zipfile.ZipInfo(rel)
            zi.compress_type = zipfile.ZIP_DEFLATED
            zi.external_attr = (stat.S_IFREG | mode) << 16
            with open(full, "rb") as fh:
                zf.writestr(zi, fh.read())
PY
  fi
  echo "==> Packaged ${ZIP_PATH} (cross-built on Linux; run on macOS for .icns, codesign, and .dmg)"
fi

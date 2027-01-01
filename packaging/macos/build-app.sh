#!/usr/bin/env bash
set -euo pipefail

# Builds a clean, self-contained macOS Sonar.app bundle, .zip archive, and (on macOS) signed .dmg installer.
# Usage: ./packaging/macos/build-app.sh [arm64|amd64] [version]
#
# On macOS this requires a stable code-signing identity so TCC permissions survive
# rebuilds. Run packaging/macos/setup-local-signing.sh once, or set
# SONAR_CODESIGN_IDENTITY. Developer ID Application identities are signed with
# Hardened Runtime and a secure timestamp; set SONAR_NOTARIZE=1 (with
# SONAR_NOTARY_KEY_PATH, SONAR_NOTARY_KEY_ID and SONAR_NOTARY_ISSUER_ID) to also
# notarize and staple both the .app and .dmg. SONAR_ALLOW_ADHOC=1 explicitly
# permits an unstable ad-hoc build for local tests.
# Set SONAR_APP_ONLY=1 to stop after building Sonar.app (skips .zip and .dmg).

ARCH="${1:-arm64}"
VERSION="${2:-0.3.0}"
COMMIT="$(git rev-parse --short HEAD 2>/dev/null || echo none)"
BUILD_DATE="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
# shellcheck disable=SC1091
source "${ROOT_DIR}/packaging/go-build-flags.env"
# shellcheck source=packaging/macos/hdiutil.sh
source "${ROOT_DIR}/packaging/macos/hdiutil.sh"
OUT_DIR="${ROOT_DIR}/dist/macos-${ARCH}"
APP_DIR="${OUT_DIR}/Sonar.app"
LOCAL_SIGN_IDENTITY="Sonar Local Signing"
SIGN_IDENTITY="${SONAR_CODESIGN_IDENTITY:-}"
ALLOW_ADHOC="${SONAR_ALLOW_ADHOC:-0}"
APP_ONLY="${SONAR_APP_ONLY:-0}"
SIGNING_MODE="${SONAR_SIGNING_MODE:-release}"
NOTARIZE="${SONAR_NOTARIZE:-0}"

if [[ "${NOTARIZE}" == "1" && "$(uname -s)" != "Darwin" ]]; then
  echo "Error: SONAR_NOTARIZE=1 is only supported on macOS." >&2
  exit 1
fi

if [[ "$(uname -s)" == "Darwin" ]]; then
  if [[ -z "${SIGN_IDENTITY}" ]] && security find-identity -v -p codesigning 2>/dev/null | grep -Fq "\"${LOCAL_SIGN_IDENTITY}\""; then
    SIGN_IDENTITY="${LOCAL_SIGN_IDENTITY}"
  fi
  if [[ -z "${SIGN_IDENTITY}" && "${ALLOW_ADHOC}" != "1" ]]; then
    cat >&2 <<EOF
Error: no stable macOS code-signing identity was found.

Run packaging/macos/setup-local-signing.sh once, then rebuild. This keeps the
app identity stable so macOS can retain Files & Folders and Full Disk Access
permissions across launches.

For an intentionally ad-hoc public build, set SONAR_ALLOW_ADHOC=1.
EOF
    exit 1
  fi
  if [[ -n "${SIGN_IDENTITY}" && -z "${SONAR_SIGNING_MODE:-}" ]]; then
    case "${SIGN_IDENTITY}" in
      "Developer ID Application:"*) SIGNING_MODE="release" ;;
      *) SIGNING_MODE="local" ;;
    esac
  fi
  if [[ "${NOTARIZE}" == "1" ]]; then
    if [[ "${SIGN_IDENTITY}" != "Developer ID Application:"* ]]; then
      echo "Error: SONAR_NOTARIZE=1 requires a Developer ID Application signing identity." >&2
      exit 1
    fi
    for var in SONAR_NOTARY_KEY_PATH SONAR_NOTARY_KEY_ID SONAR_NOTARY_ISSUER_ID; do
      if [[ -z "${!var:-}" ]]; then
        echo "Error: SONAR_NOTARIZE=1 requires ${var}." >&2
        exit 1
      fi
    done
    if [[ ! -f "${SONAR_NOTARY_KEY_PATH}" ]]; then
      echo "Error: notarization key file not found: ${SONAR_NOTARY_KEY_PATH}" >&2
      exit 1
    fi
    SIGNING_MODE="release"
  fi
fi

rm -rf "${OUT_DIR}"
mkdir -p "${APP_DIR}/Contents/MacOS" "${APP_DIR}/Contents/Resources"

echo "==> Building Sonar binary for darwin/${ARCH} (CGO_ENABLED=0, signing_mode=${SIGNING_MODE})..."
(
  cd "${ROOT_DIR}"
  GOOS=darwin GOARCH="${ARCH}" CGO_ENABLED=0 go build \
    ${SONAR_GO_GCFLAGS} \
    -trimpath \
    -ldflags="-s -w -X github.com/11ucas/sonar/internal/version.Version=${VERSION} -X github.com/11ucas/sonar/internal/version.Commit=${COMMIT} -X github.com/11ucas/sonar/internal/version.BuildDate=${BUILD_DATE} -X github.com/11ucas/sonar/internal/version.SigningMode=${SIGNING_MODE}" \
    -o "${APP_DIR}/Contents/MacOS/sonar" \
    ./cmd/sonar
)
chmod 0755 "${APP_DIR}/Contents/MacOS/sonar"

sed "s/__VERSION__/${VERSION}/g" "${ROOT_DIR}/packaging/macos/Info.plist.tmpl" \
  > "${APP_DIR}/Contents/Info.plist"

# Keep LaunchAgent template inside the bundle so archives never have multiple top-level items.
cp "${ROOT_DIR}/packaging/macos/com.11ucas.sonar.daemon.plist" "${APP_DIR}/Contents/Resources/"

mkdir -p "${APP_DIR}/Contents/Resources/zh-Hans.lproj"
cp "${ROOT_DIR}/packaging/macos/zh-Hans.lproj/InfoPlist.strings" \
  "${APP_DIR}/Contents/Resources/zh-Hans.lproj/InfoPlist.strings"

if [[ -f "${ROOT_DIR}/packaging/icon.svg" ]]; then
  cp "${ROOT_DIR}/packaging/icon.svg" "${APP_DIR}/Contents/Resources/AppIcon.svg"
fi

if [[ "$(uname -s)" == "Darwin" ]]; then
  echo "==> Building macOS 26+ FSKit extension..."
  "${ROOT_DIR}/packaging/macos/build-fskit.sh" "${APP_DIR}" "${ARCH}" "${VERSION}"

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

  # Strip any stray extended attributes before signing.
  xattr -cr "${APP_DIR}" 2>/dev/null || true
  if [[ -n "${SIGN_IDENTITY}" ]]; then
    echo "==> Signing Sonar.app with stable identity: ${SIGN_IDENTITY}"
    SIGN_ARGS=(--force --sign "${SIGN_IDENTITY}")
    DMG_SIGN_ARGS=(--force --sign "${SIGN_IDENTITY}")
    if [[ "${SIGN_IDENTITY}" == "Developer ID Application:"* ]]; then
      echo "==> Enabling Hardened Runtime and secure timestamp for Developer ID signing"
      SIGN_ARGS+=(--timestamp --options runtime)
      DMG_SIGN_ARGS+=(--timestamp)
    fi
    APPEX_DIR="${APP_DIR}/Contents/PlugIns/SonarFSKit.appex"
    APPEX_ENTITLEMENTS="${ROOT_DIR}/packaging/macos/fskit/SonarFSKit.entitlements"
    if [[ -d "${APPEX_DIR}" ]]; then
      echo "==> Signing SonarFSKit.appex with FSKit entitlements"
      if [[ ! -f "${APPEX_DIR}/Contents/embedded.provisionprofile" ]]; then
        echo "==> WARNING: SonarFSKit.appex has no embedded.provisionprofile; AMFI will reject com.apple.developer.fskit.fsmodule on launch. Set SONAR_FSKIT_PROVISIONING_PROFILE to a Developer ID profile for com.11ucas.sonar.mountfs." >&2
      fi
      codesign "${SIGN_ARGS[@]}" --entitlements "${APPEX_ENTITLEMENTS}" "${APPEX_DIR}"
    fi
    if [[ -f "${APP_DIR}/Contents/MacOS/sonar-fskit-probe" ]]; then
      codesign "${SIGN_ARGS[@]}" "${APP_DIR}/Contents/MacOS/sonar-fskit-probe"
    fi
    codesign "${SIGN_ARGS[@]}" "${APP_DIR}/Contents/MacOS/sonar"
    codesign "${SIGN_ARGS[@]}" "${APP_DIR}"
  else
    echo "==> WARNING: applying ad-hoc signature; macOS privacy permissions will not be stable."
    APPEX_DIR="${APP_DIR}/Contents/PlugIns/SonarFSKit.appex"
    APPEX_ENTITLEMENTS="${ROOT_DIR}/packaging/macos/fskit/SonarFSKit.entitlements"
    if [[ -d "${APPEX_DIR}" ]]; then
      codesign --force --sign - --entitlements "${APPEX_ENTITLEMENTS}" "${APPEX_DIR}"
    fi
    if [[ -f "${APP_DIR}/Contents/MacOS/sonar-fskit-probe" ]]; then
      codesign --force --sign - "${APP_DIR}/Contents/MacOS/sonar-fskit-probe"
    fi
    codesign --force --sign - "${APP_DIR}/Contents/MacOS/sonar"
    codesign --force --sign - "${APP_DIR}"
  fi
  codesign --verify --deep --strict --verbose=2 "${APP_DIR}"

  if [[ "${NOTARIZE}" == "1" ]]; then
    "${ROOT_DIR}/packaging/macos/notarize.sh" "${APP_DIR}"
    echo "==> Assessing notarized Sonar.app with Gatekeeper"
    spctl --assess --type execute --verbose=2 "${APP_DIR}"
  fi

  if [[ "${APP_ONLY}" == "1" ]]; then
    echo "==> Built Sonar.app only (SONAR_APP_ONLY=1): ${APP_DIR}"
    exit 0
  fi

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
  create_and_verify_dmg() {
    hdiutil_retry create -volname "Sonar" -srcfolder "${DMG_STAGE}" -ov -format UDZO "${DMG_PATH}" >/dev/null
    hdiutil_retry verify "${DMG_PATH}" >/dev/null
  }
  hdiutil_with_lock create_and_verify_dmg
  if [[ "${NOTARIZE}" == "1" ]]; then
    echo "==> Signing ${DMG_PATH} with ${SIGN_IDENTITY}"
    codesign "${DMG_SIGN_ARGS[@]}" "${DMG_PATH}"
    "${ROOT_DIR}/packaging/macos/notarize.sh" "${DMG_PATH}"
    echo "==> Assessing notarized disk image with Gatekeeper"
    spctl --assess --type open --context context:primary-signature --verbose=2 "${DMG_PATH}"
  fi
  rm -rf "${DMG_STAGE}"
  echo "==> Packaged ${DMG_PATH}"
else
  if [[ "${APP_ONLY}" == "1" ]]; then
    echo "==> Built Sonar.app only (SONAR_APP_ONLY=1): ${APP_DIR}"
    exit 0
  fi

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

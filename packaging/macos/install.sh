#!/usr/bin/env bash
set -euo pipefail

# One-line macOS installer for Sonar (downloads via curl without browser quarantine).
# Usage:
#   curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash
#   curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash -s -- --with-daemon
#   curl -fsSL https://raw.githubusercontent.com/11ucas/Sonar/main/packaging/macos/install.sh | bash -s -- --version v0.3.1 --user
#   curl -fsSL .../install.sh | bash -s -- --version v0.4.7-alpha.demo.abc1234 --base-url https://raw.githubusercontent.com/11ucas/Sonar/alpha-builds

REPO="11ucas/Sonar"
TAG=""
BASE_URL=""
USER_INSTALL=0
WITH_DAEMON=0
LAUNCH_AFTER=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    --version|-v)
      TAG="${2:-}"
      shift 2
      ;;
    --base-url)
      BASE_URL="${2:-}"
      shift 2
      ;;
    --user)
      USER_INSTALL=1
      shift
      ;;
    --with-daemon)
      WITH_DAEMON=1
      shift
      ;;
    --open)
      LAUNCH_AFTER=1
      shift
      ;;
    -h|--help)
      echo "Usage: install.sh [--version vX.Y.Z] [--base-url URL] [--user] [--with-daemon] [--open]"
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      exit 1
      ;;
  esac
done

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "This installer is for macOS only." >&2
  exit 1
fi

RAW_ARCH="$(uname -m)"
case "${RAW_ARCH}" in
  arm64|aarch64) ARCH="arm64" ;;
  x86_64|amd64)  ARCH="amd64" ;;
  *)
    echo "Unsupported macOS architecture: ${RAW_ARCH}" >&2
    exit 1
    ;;
esac

if [[ -z "${TAG}" ]]; then
  echo "==> Querying latest Sonar release..."
  TAG="$(curl -fsSL "https://api.github.com/repos/${REPO}/releases/latest" | sed -n 's/.*"tag_name"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' | head -n 1)"
  if [[ -z "${TAG}" ]]; then
    echo "Failed to resolve latest release tag from GitHub." >&2
    exit 1
  fi
fi

VERSION="${TAG#v}"
ASSET="Sonar-${VERSION}-darwin-${ARCH}.zip"
if [[ -n "${BASE_URL}" ]]; then
  # Alpha builds are hosted on the alpha-builds branch, not in Releases.
  SLUG="$(printf '%s' "${VERSION}" | sed -E 's/^[0-9]+\.[0-9]+\.[0-9]+-alpha\.([^.]+)\..*/\1/')"
  SHA="$(printf '%s' "${VERSION}" | sed -E 's/.*\.([0-9a-f]+)$/\1/')"
  if [[ -z "${SLUG}" || "${SLUG}" == "${VERSION}" || -z "${SHA}" || "${SHA}" == "${VERSION}" ]]; then
    echo "--base-url requires an alpha version: vX.Y.Z-alpha.<slug>.<sha>" >&2
    exit 1
  fi
  URL="${BASE_URL%/}/builds/${SLUG}/${SHA}/${ASSET}"
else
  URL="https://github.com/${REPO}/releases/download/${TAG}/${ASSET}"
fi

TMP_DIR="$(mktemp -d)"
trap 'rm -rf "${TMP_DIR}"' EXIT

echo "==> Downloading ${ASSET} (${TAG})..."
curl -fL --progress-bar "${URL}" -o "${TMP_DIR}/${ASSET}"

echo "==> Extracting Sonar.app..."
ditto -x -k "${TMP_DIR}/${ASSET}" "${TMP_DIR}/extracted"

if [[ ! -d "${TMP_DIR}/extracted/Sonar.app" ]]; then
  echo "Error: Sonar.app not found inside ${ASSET}" >&2
  exit 1
fi

# Defensively clear any extended attributes.
xattr -cr "${TMP_DIR}/extracted/Sonar.app" 2>/dev/null || true

if [[ "${USER_INSTALL}" == "1" ]]; then
  APP_DEST="${HOME}/Applications"
else
  APP_DEST="/Applications"
fi
mkdir -p "${APP_DEST}"

TARGET_APP="${APP_DEST}/Sonar.app"
echo "==> Installing to ${TARGET_APP}..."
if [[ -w "${APP_DEST}" ]]; then
  rm -rf "${TARGET_APP}"
  ditto "${TMP_DIR}/extracted/Sonar.app" "${TARGET_APP}"
  xattr -cr "${TARGET_APP}" 2>/dev/null || true
else
  sudo rm -rf "${TARGET_APP}"
  sudo ditto "${TMP_DIR}/extracted/Sonar.app" "${TARGET_APP}"
  sudo xattr -cr "${TARGET_APP}" 2>/dev/null || true
fi

if [[ "${WITH_DAEMON}" == "1" ]]; then
  PLIST_SRC="${TARGET_APP}/Contents/Resources/com.11ucas.sonar.daemon.plist"
  PLIST_DST="${HOME}/Library/LaunchAgents/com.11ucas.sonar.daemon.plist"
  mkdir -p "${HOME}/Library/LaunchAgents"
  sed "s|/Applications/Sonar.app|${TARGET_APP}|g" "${PLIST_SRC}" > "${PLIST_DST}"
  launchctl unload "${PLIST_DST}" 2>/dev/null || true
  launchctl load -w "${PLIST_DST}"
  echo "==> Installed and started sonar daemon LaunchAgent"
fi

echo "==> Sonar ${TAG} installed successfully at ${TARGET_APP}"
echo "    Launch with: open -a \"${TARGET_APP}\""

if [[ "${LAUNCH_AFTER}" == "1" ]]; then
  open -a "${TARGET_APP}"
fi

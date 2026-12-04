#!/usr/bin/env bash
set -euo pipefail

# Installs Sonar desktop binary, icon, .desktop entry, and optional systemd user daemon on Linux.
# Usage: ./packaging/linux/install.sh [--with-daemon]

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
PREFIX_BIN="${HOME}/.local/bin"
APPS_DIR="${XDG_DATA_HOME:-${HOME}/.local/share}/applications"
ICONS_DIR="${XDG_DATA_HOME:-${HOME}/.local/share}/icons/hicolor/scalable/apps"
SYSTEMD_DIR="${XDG_CONFIG_HOME:-${HOME}/.config}/systemd/user"

BIN_SRC="${ROOT_DIR}/bin/sonar"
if [[ ! -x "${BIN_SRC}" ]]; then
  echo "==> Building bin/sonar..."
  (cd "${ROOT_DIR}" && make build)
fi

mkdir -p "${PREFIX_BIN}" "${APPS_DIR}" "${ICONS_DIR}" "${SYSTEMD_DIR}"
install -m 0755 "${BIN_SRC}" "${PREFIX_BIN}/sonar"
install -m 0644 "${ROOT_DIR}/packaging/linux/sonar.desktop" "${APPS_DIR}/sonar.desktop"
install -m 0644 "${ROOT_DIR}/packaging/icon.svg" "${ICONS_DIR}/sonar.svg"
install -m 0644 "${ROOT_DIR}/packaging/linux/sonar-daemon.service" "${SYSTEMD_DIR}/sonar-daemon.service"

if command -v update-desktop-database >/dev/null 2>&1; then
  update-desktop-database "${APPS_DIR}" 2>/dev/null || true
fi

echo "==> Installed sonar to ${PREFIX_BIN}/sonar"
echo "==> Installed desktop entry to ${APPS_DIR}/sonar.desktop"
echo "==> Installed systemd user unit to ${SYSTEMD_DIR}/sonar-daemon.service"

if [[ "${1:-}" == "--with-daemon" ]] && command -v systemctl >/dev/null 2>&1; then
  systemctl --user daemon-reload
  systemctl --user enable --now sonar-daemon.service
  echo "==> Enabled and started sonar-daemon.service"
fi

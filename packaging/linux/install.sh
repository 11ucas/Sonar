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

# Install Linux file-manager context menu ("Send to Sonar") for GNOME Nautilus & KDE Dolphin.
NAUTILUS_DIR="${XDG_DATA_HOME:-${HOME}/.local/share}/nautilus/scripts"
DOLPHIN_DIR="${XDG_DATA_HOME:-${HOME}/.local/share}/kio/servicemenus"
mkdir -p "${NAUTILUS_DIR}" "${DOLPHIN_DIR}"
cat > "${NAUTILUS_DIR}/Send to Sonar" <<EOF
#!/usr/bin/env bash
set -euo pipefail
IFS=\$'\n'
if [ -n "\${NAUTILUS_SCRIPT_SELECTED_FILE_PATHS:-}" ]; then
  args=()
  for p in \$NAUTILUS_SCRIPT_SELECTED_FILE_PATHS; do
    [ -n "\$p" ] && args+=("\$p")
  done
  if [ "\${#args[@]}" -gt 0 ]; then
    exec "${PREFIX_BIN}/sonar" send "\${args[@]}"
  fi
fi
if [ "\$#" -gt 0 ]; then
  exec "${PREFIX_BIN}/sonar" send "\$@"
fi
EOF
chmod 0755 "${NAUTILUS_DIR}/Send to Sonar"

cat > "${DOLPHIN_DIR}/sonar-send.desktop" <<EOF
[Desktop Entry]
Type=Service
MimeType=all/all;
Actions=SendToSonar;
X-KDE-Priority=TopLevel

[Desktop Action SendToSonar]
Name=Send to Sonar
Name[zh_CN]=发送到 Sonar
Icon=sonar
Exec=${PREFIX_BIN}/sonar send %F
EOF
echo "==> Installed Send to Sonar context menus for Nautilus and Dolphin"

if [[ "${1:-}" == "--with-daemon" ]] && command -v systemctl >/dev/null 2>&1; then
  systemctl --user daemon-reload
  systemctl --user enable --now sonar-daemon.service
  echo "==> Enabled and started sonar-daemon.service"
fi

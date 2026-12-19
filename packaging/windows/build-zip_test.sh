#!/usr/bin/env bash
set -euo pipefail

# Verifies Windows packaging: GUI vs console PE subsystem, portable ZIP contents,
# and (when makensis is available) that the NSIS installer builds.
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "${TMP}"' EXIT

export SONAR_DIST_DIR="${TMP}/dist"

"${ROOT}/packaging/windows/build-zip.sh" amd64 0.4.8-test

python3 - "${TMP}/dist" <<'PY'
import os
import struct
import sys
import zipfile

dist = sys.argv[1]
archive = os.path.join(dist, "Sonar-0.4.8-test-windows-amd64.zip")
with zipfile.ZipFile(archive) as zf:
    names = set(zf.namelist())
    prefix = "Sonar-0.4.8-test-windows-amd64/"
    for required in ["sonar.exe", "sonar-cli.exe", "sonar.ico", "README.md", "LICENSE"]:
        assert prefix + required in names, (required, sorted(names))
    paths = {}
    for name in ["sonar.exe", "sonar-cli.exe"]:
        out = os.path.join(dist, "extracted-" + name)
        with open(out, "wb") as fh:
            fh.write(zf.read(prefix + name))
        paths[name] = out

def pe_subsystem(path):
    with open(path, "rb") as fh:
        data = fh.read()
    pe = struct.unpack_from("<I", data, 0x3C)[0]
    assert data[pe:pe + 4] == b"PE\x00\x00", path
    opt = pe + 24
    magic = struct.unpack_from("<H", data, opt)[0]
    assert magic in (0x10B, 0x20B), (path, hex(magic))
    return struct.unpack_from("<H", data, opt + 68)[0]

# IMAGE_SUBSYSTEM_WINDOWS_GUI = 2, IMAGE_SUBSYSTEM_WINDOWS_CUI = 3.
gui = pe_subsystem(paths["sonar.exe"])
cli = pe_subsystem(paths["sonar-cli.exe"])
assert gui == 2, f"sonar.exe subsystem = {gui}, want GUI (2)"
assert cli == 3, f"sonar-cli.exe subsystem = {cli}, want console (3)"
print("windows zip/pe ok")
PY

if command -v makensis >/dev/null 2>&1; then
  "${ROOT}/packaging/windows/build-installer.sh" amd64 0.4.8-test
  installer="${SONAR_DIST_DIR}/Sonar-0.4.8-test-windows-amd64-setup.exe"
  [[ -f "${installer}" ]] || { echo "FAIL: installer not built at ${installer}" >&2; exit 1; }
  python3 - "${installer}" <<'PY'
import struct
import sys

path = sys.argv[1]
with open(path, "rb") as fh:
    data = fh.read()
assert data[:2] == b"MZ", "installer is not a PE executable"
pe = struct.unpack_from("<I", data, 0x3C)[0]
assert data[pe:pe + 4] == b"PE\x00\x00", "installer missing PE header"
assert b"NullsoftInst" in data, "installer missing NSIS signature"
print("windows installer ok")
PY
else
  echo "SKIP: makensis not installed; installer build not verified"
fi

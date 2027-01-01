#!/usr/bin/env bash
set -euo pipefail

# Verifies Windows packaging: embedded icon/manifest/version resources, GUI vs
# console PE subsystem, prebuilt binary reuse, portable ZIP contents, SignPath
# artifact configurations, and (when makensis is available) NSIS installer build.
ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
TMP="$(mktemp -d)"
trap 'rm -rf "${TMP}"' EXIT

export SONAR_DIST_DIR="${TMP}/dist"
BINARIES="${TMP}/binaries-amd64"

"${ROOT}/packaging/windows/build-binaries.sh" amd64 0.4.8-test "${BINARIES}"

for name in sonar.exe sonar-cli.exe sonar-mount.exe; do
  mkdir -p "${TMP}/resources-${name}"
  (
    cd "${ROOT}"
    CGO_ENABLED=0 go tool go-winres extract \
      --dir "${TMP}/resources-${name}" \
      --xml-manifest \
      "${BINARIES}/${name}"
  ) >/dev/null
done

SONAR_WINDOWS_BINARIES_DIR="${BINARIES}" "${ROOT}/packaging/windows/build-zip.sh" amd64 0.4.8-test

python3 - "${TMP}" "${ROOT}" <<'PY'
import json
import os
import struct
import sys
import zipfile
import xml.etree.ElementTree as ET

tmp, root = sys.argv[1], sys.argv[2]
dist = os.path.join(tmp, "dist")
archive = os.path.join(dist, "Sonar-0.4.8-test-windows-amd64.zip")
with zipfile.ZipFile(archive) as zf:
    names = set(zf.namelist())
    prefix = "Sonar-0.4.8-test-windows-amd64/"
    for required in ["sonar.exe", "sonar-cli.exe", "sonar-mount.exe", "sonar.ico", "README.md", "LICENSE"]:
        assert prefix + required in names, (required, sorted(names))
    paths = {}
    for name in ["sonar.exe", "sonar-cli.exe", "sonar-mount.exe"]:
        out = os.path.join(dist, "extracted-" + name)
        with open(out, "wb") as fh:
            fh.write(zf.read(prefix + name))
        paths[name] = out

PE_MAGIC = bytes.fromhex("50450000")

def pe_subsystem(path):
    with open(path, "rb") as fh:
        data = fh.read()
    pe = struct.unpack_from("<I", data, 0x3C)[0]
    assert data[pe:pe + 4] == PE_MAGIC, path
    opt = pe + 24
    magic = struct.unpack_from("<H", data, opt)[0]
    assert magic in (0x10B, 0x20B), (path, hex(magic))
    return struct.unpack_from("<H", data, opt + 68)[0]

# IMAGE_SUBSYSTEM_WINDOWS_GUI = 2, IMAGE_SUBSYSTEM_WINDOWS_CUI = 3.
gui = pe_subsystem(paths["sonar.exe"])
cli = pe_subsystem(paths["sonar-cli.exe"])
assert gui == 2, f"sonar.exe subsystem = {gui}, want GUI (2)"
assert cli == 3, f"sonar-cli.exe subsystem = {cli}, want console (3)"
assert pe_subsystem(paths["sonar-mount.exe"]) == 3, "sonar-mount.exe subsystem must be console (3)"

for name in ["sonar.exe", "sonar-cli.exe"]:
    res_dir = os.path.join(tmp, "resources-" + name)
    with open(os.path.join(res_dir, "winres.json"), encoding="utf-8") as fh:
        res = json.load(fh)
    assert "RT_GROUP_ICON" in res, (name, res.keys())
    assert os.path.getsize(os.path.join(res_dir, "#1_0000.ico")) > 0, name
    manifest = open(os.path.join(res_dir, "app.manifest"), encoding="utf-8").read()
    assert "requestedExecutionLevel" in manifest and "asInvoker" in manifest, name
    assert "dpiAwareness" in manifest, name
    version = res["RT_VERSION"]["#1"]["0409"]
    assert version["fixed"]["file_version"] == "0.4.8.0", version
    info = version["info"]["0409"]
    assert info["ProductName"] == "Sonar", info
    assert info["ProductVersion"] == "0.4.8-test", info
    assert info["FileVersion"] == "0.4.8-test", info
    assert info["LegalCopyright"] == "Apache License 2.0", info
    assert info["OriginalFilename"] == name, info
    descriptions = {
        "sonar.exe": "Sonar File Manager",
        "sonar-cli.exe": "Sonar Command Line",
        "sonar-mount.exe": "Sonar Mount Helper",
    }
    assert info["FileDescription"] == descriptions[name], info

# SignPath artifact configurations must stay well-formed and match our metadata.
for cfg in ["signpath-binaries.xml", "signpath-installer.xml"]:
    tree = ET.parse(os.path.join(root, "packaging", "windows", cfg))
    ns = {"sp": "http://signpath.io/artifact-configuration/v1"}
    assert tree.getroot().find("sp:zip-file", ns) is not None, cfg
    assert tree.getroot().find(".//sp:authenticode-sign", ns) is not None, cfg
print("windows zip/pe/resources/signpath-config ok")
PY

if command -v makensis >/dev/null 2>&1; then
  SONAR_WINDOWS_BINARIES_DIR="${BINARIES}" "${ROOT}/packaging/windows/build-installer.sh" amd64 0.4.8-test
  installer="${SONAR_DIST_DIR}/Sonar-0.4.8-test-windows-amd64-setup.exe"
  [[ -f "${installer}" ]] || { echo "FAIL: installer not built at ${installer}" >&2; exit 1; }
  python3 - "${installer}" <<'PY'
import struct
import sys

PE_MAGIC = bytes.fromhex("50450000")
path = sys.argv[1]
with open(path, "rb") as fh:
    data = fh.read()
assert data[:2] == b"MZ", "installer is not a PE executable"
pe = struct.unpack_from("<I", data, 0x3C)[0]
assert data[pe:pe + 4] == PE_MAGIC, "installer missing PE header"
assert b"NullsoftInst" in data, "installer missing NSIS signature"
def u16(s):
    return s.encode("utf-16le")
for value in ["Sonar", "0.4.8-test", "Apache License 2.0", "Sonar-0.4.8-test-windows-amd64-setup.exe", "OriginalFilename"]:
    assert u16(value) in data, f"installer missing version metadata: {value}"
print("windows installer ok")
PY
else
  echo "SKIP: makensis not installed; installer build not verified"
fi

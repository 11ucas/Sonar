#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="${ROOT}/packaging/r2-publish.sh"

TMP="$(mktemp -d "${TMPDIR:-/tmp}/r2-publish-test.XXXXXX")"
trap 'rm -rf "${TMP}"' EXIT

DIST="${TMP}/dist"
mkdir -p "${DIST}"
printf 'darwin-archive' > "${DIST}/Sonar-1.2.3-darwin-arm64.zip"
printf 'linux-archive' > "${DIST}/sonar-1.2.3-linux-amd64.tar.gz"
printf 'windows-setup' > "${DIST}/Sonar-1.2.3-windows-amd64-setup.exe"
(
  cd "${DIST}"
  shasum -a 256 Sonar-1.2.3-darwin-arm64.zip sonar-1.2.3-linux-amd64.tar.gz Sonar-1.2.3-windows-amd64-setup.exe > SHA256SUMS.txt
)

"${SCRIPT}" manifest "${DIST}" 1.2.3 v1.2.3 https://r2.mysonar.app/releases/v1.2.3 \
  https://github.com/11ucas/Sonar/releases/tag/v1.2.3 2026-12-19T00:00:00Z > "${TMP}/manifest.json"

python3 - "${TMP}/manifest.json" "${DIST}" <<'PY'
import hashlib
import json
import os
import sys

manifest_path, dist = sys.argv[1], sys.argv[2]
with open(manifest_path, encoding="utf-8") as fh:
    data = json.load(fh)
assert data["schema_version"] == 1, data
assert data["channel"] == "stable"
assert data["version"] == "1.2.3"
assert data["tag"] == "v1.2.3"
assert data["published_at"] == "2026-12-19T00:00:00Z"
assert data["release_url"] == "https://github.com/11ucas/Sonar/releases/tag/v1.2.3"
assert data["checksums_url"] == "https://r2.mysonar.app/releases/v1.2.3/SHA256SUMS.txt"
by_name = {a["name"]: a for a in data["assets"]}
assert set(by_name) == {"Sonar-1.2.3-darwin-arm64.zip", "sonar-1.2.3-linux-amd64.tar.gz", "Sonar-1.2.3-windows-amd64-setup.exe"}
for name, asset in by_name.items():
    path = os.path.join(dist, name)
    assert asset["size"] == os.path.getsize(path)
    with open(path, "rb") as fh:
        assert asset["sha256"] == hashlib.sha256(fh.read()).hexdigest()
    assert asset["url"] == f"https://r2.mysonar.app/releases/v1.2.3/{name}"
print("manifest ok")
PY

# Empty/partial checksum coverage must fail instead of publishing broken metadata.
cp "${DIST}/SHA256SUMS.txt" "${TMP}/SHA256SUMS.bak"
grep -v 'linux-amd64' "${TMP}/SHA256SUMS.bak" > "${DIST}/SHA256SUMS.txt"
if "${SCRIPT}" manifest "${DIST}" 1.2.3 v1.2.3 https://r2.mysonar.app/releases/v1.2.3 >/dev/null 2>&1; then
  echo "FAIL: manifest should reject missing checksum" >&2
  exit 1
fi
cp "${TMP}/SHA256SUMS.bak" "${DIST}/SHA256SUMS.txt"

# Stub AWS CLI to verify upload order, headers, and manifest upload.
FAKEBIN="${TMP}/bin"
mkdir -p "${FAKEBIN}"
cat > "${FAKEBIN}/aws" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${AWS_LOG}"
if [[ "$1" == "s3" && "$2" == "cp" ]]; then
  if [[ "$4" == *"/releases/latest.json" ]]; then
    cp "$3" "${CAPTURE_MANIFEST}"
  fi
fi
EOF
chmod +x "${FAKEBIN}/aws"

export PATH="${FAKEBIN}:${PATH}"
export AWS_LOG="${TMP}/aws.log"
export CAPTURE_MANIFEST="${TMP}/uploaded-latest.json"
export R2_ENDPOINT="https://account.r2.cloudflarestorage.com"
export R2_PUBLIC_BASE="https://r2.mysonar.app"

"${SCRIPT}" publish-stable "${DIST}" 1.2.3 v1.2.3 sonar-releases

python3 - "${AWS_LOG}" "${CAPTURE_MANIFEST}" <<'PY'
import json
import sys

log_path, manifest_path = sys.argv[1:3]
lines = [l.strip() for l in open(log_path, encoding="utf-8") if l.strip()]
assert len(lines) == 5, lines
def find(token):
    matches = [line for line in lines if token in line]
    assert len(matches) == 1, (token, lines)
    return matches[0]
zip_line = find("s3://sonar-releases/releases/v1.2.3/Sonar-1.2.3-darwin-arm64.zip")
assert "max-age=31536000, immutable" in zip_line, zip_line
assert "application/zip" in zip_line, zip_line
assert "max-age=31536000, immutable" in find("SHA256SUMS.txt")
setup_line = find("Sonar-1.2.3-windows-amd64-setup.exe")
assert "application/vnd.microsoft.portable-executable" in setup_line, setup_line
latest_line = find("latest.json")
assert lines[-1] == latest_line, lines
assert "max-age=30" in latest_line, latest_line
with open(manifest_path, encoding="utf-8") as fh:
    data = json.load(fh)
assert data["version"] == "1.2.3"
print("publish-stable ok")
PY

SITE="${TMP}/site"
mkdir -p "${SITE}/builds/demo/abc1234"
printf '{}' > "${SITE}/alphas.json"
printf '<html></html>' > "${SITE}/index.html"
: > "${AWS_LOG}"
"${SCRIPT}" publish-site "${SITE}" sonar-releases
grep -q 's3 sync .*/builds s3://sonar-releases/alpha/builds .*--delete' "${AWS_LOG}" || {
  echo "FAIL: publish-site did not sync builds with --delete" >&2
  cat "${AWS_LOG}" >&2
  exit 1
}
grep -q 's3://sonar-releases/alpha/alphas.json' "${AWS_LOG}" || {
  echo "FAIL: publish-site did not upload alphas.json" >&2
  exit 1
}
echo "publish-site ok"

MEDIA="${TMP}/media"
mkdir -p "${MEDIA}/zh" "${MEDIA}/en"
printf 'video-bytes' > "${MEDIA}/zh/hero.mp4"
printf 'poster-bytes' > "${MEDIA}/en/hero-poster.jpg"
printf 'png-bytes' > "${MEDIA}/zh/01-platforms.png"
: > "${AWS_LOG}"
"${SCRIPT}" publish-media "${MEDIA}" sonar-releases
python3 - "${AWS_LOG}" <<'PY'
import sys

lines = [l.strip() for l in open(sys.argv[1], encoding="utf-8") if l.strip()]
assert len(lines) == 3, lines
by_key = {}
for line in lines:
    key = line.split(" ")[3]
    by_key[key] = line
video = by_key["s3://sonar-releases/website/media/zh/hero.mp4"]
assert "--content-type video/mp4" in video, video
assert "--cache-control public, max-age=31536000, immutable" in video, video
poster = by_key["s3://sonar-releases/website/media/en/hero-poster.jpg"]
assert "--content-type image/jpeg" in poster, poster
image = by_key["s3://sonar-releases/website/media/zh/01-platforms.png"]
assert "--content-type image/png" in image, image
print("publish-media ok")
PY

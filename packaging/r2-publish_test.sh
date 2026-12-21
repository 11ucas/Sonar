#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="${ROOT}/packaging/r2-publish.sh"

TMP="$(mktemp -d "${TMPDIR:-/tmp}/r2-publish-test.XXXXXX")"
trap 'rm -rf "${TMP}"' EXIT

# Stub AWS CLI to verify upload paths, headers, and content types.
FAKEBIN="${TMP}/bin"
mkdir -p "${FAKEBIN}"
cat > "${FAKEBIN}/aws" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "${AWS_LOG}"
EOF
chmod +x "${FAKEBIN}/aws"

export PATH="${FAKEBIN}:${PATH}"
export AWS_LOG="${TMP}/aws.log"
export R2_ENDPOINT="https://account.r2.cloudflarestorage.com"

MEDIA="${TMP}/media"
mkdir -p "${MEDIA}/zh" "${MEDIA}/en"
printf 'video-bytes' > "${MEDIA}/zh/hero.mp4"
printf 'poster-bytes' > "${MEDIA}/en/hero-poster.jpg"
printf 'png-bytes' > "${MEDIA}/zh/01-platforms.png"
"${SCRIPT}" publish-media "${MEDIA}" sonar-releases
python3 - "${AWS_LOG}" <<'PY'
import sys

lines = [l.strip() for l in open(sys.argv[1], encoding="utf-8") if l.strip()]
assert len(lines) == 3, lines
by_key = {}
for line in lines:
    key = line.split(" ")[3]
    by_key[key] = line
video = by_key["s3://sonar-releases/media/zh/hero.mp4"]
assert "--content-type video/mp4" in video, video
assert "--cache-control public, max-age=31536000, immutable" in video, video
poster = by_key["s3://sonar-releases/media/en/hero-poster.jpg"]
assert "--content-type image/jpeg" in poster, poster
image = by_key["s3://sonar-releases/media/zh/01-platforms.png"]
assert "--content-type image/png" in image, image
print("publish-media ok")
PY

# Build artifacts are hosted on GitHub now; the uploader must reject old release/site commands.
if "${SCRIPT}" publish-stable "${MEDIA}" 1.2.3 v1.2.3 sonar-releases >/dev/null 2>&1; then
  echo "FAIL: publish-stable should not be supported" >&2
  exit 1
fi
if "${SCRIPT}" publish-site "${MEDIA}" sonar-releases >/dev/null 2>&1; then
  echo "FAIL: publish-site should not be supported" >&2
  exit 1
fi
echo "removed artifact commands rejected"

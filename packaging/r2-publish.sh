#!/usr/bin/env bash
set -euo pipefail

# Publish release artifacts to Cloudflare R2 (S3-compatible) for CDN delivery.
#
# Commands:
#   r2-publish.sh manifest <dist-dir> <version> <tag> <base-url> [release-url] [published-at]
#   r2-publish.sh publish-assets <dist-dir> <tag> <bucket>
#   r2-publish.sh publish-stable <dist-dir> <version> <tag> <bucket>
#   r2-publish.sh publish-site <site-dir> <bucket>
#   r2-publish.sh publish-media <media-dir> <bucket>
#
# Upload commands read R2_ENDPOINT (required) and optionally R2_PUBLIC_BASE
# (default: https://r2.mysonar.app). They shell out to the AWS CLI with
# R2_ACCESS_KEY_ID / R2_SECRET_ACCESS_KEY configured as AWS credentials.

usage() {
  cat <<'EOF'
Usage:
  r2-publish.sh manifest <dist-dir> <version> <tag> <base-url> [release-url] [published-at]
  r2-publish.sh publish-assets <dist-dir> <tag> <bucket>
  r2-publish.sh publish-stable <dist-dir> <version> <tag> <bucket>
  r2-publish.sh publish-site <site-dir> <bucket>
  r2-publish.sh publish-media <media-dir> <bucket>
EOF
}

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

require_aws() {
  command -v aws >/dev/null 2>&1 || fail "aws CLI is required for R2 uploads"
  [[ -n "${R2_ENDPOINT:-}" ]] || fail "R2_ENDPOINT is required"
}

content_type_for() {
  case "$1" in
    *.zip) printf 'application/zip' ;;
    *.exe) printf 'application/vnd.microsoft.portable-executable' ;;
    *.tar.gz) printf 'application/gzip' ;;
    *.dmg) printf 'application/x-apple-diskimage' ;;
    *.apk) printf 'application/vnd.android.package-archive' ;;
    *.txt) printf 'text/plain; charset=utf-8' ;;
    *.json) printf 'application/json' ;;
    *.html) printf 'text/html; charset=utf-8' ;;
    *.css) printf 'text/css; charset=utf-8' ;;
    *.js|*.mjs) printf 'text/javascript; charset=utf-8' ;;
    *.mp4) printf 'video/mp4' ;;
    *.webm) printf 'video/webm' ;;
    *.jpg|*.jpeg) printf 'image/jpeg' ;;
    *.png) printf 'image/png' ;;
    *.gif) printf 'image/gif' ;;
    *.svg) printf 'image/svg+xml' ;;
    *.webp) printf 'image/webp' ;;
    *.avif) printf 'image/avif' ;;
    *.ico) printf 'image/x-icon' ;;
    *) printf 'application/octet-stream' ;;
  esac
}

render_manifest() {
  local dist="$1" version="$2" tag="$3" base="$4" release_url="${5:-}" published="${6:-}"
  [[ -d "${dist}" ]] || fail "dist directory not found: ${dist}"
  [[ -n "${version}" && -n "${tag}" && -n "${base}" ]] || fail "version, tag, and base URL are required"
  if [[ -z "${published}" ]]; then
    published="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  fi
  if [[ -z "${release_url}" ]]; then
    release_url="https://github.com/11ucas/Sonar/releases/tag/${tag}"
  fi
  base="${base%/}"
  python3 - "${dist}" "${version}" "${tag}" "${base}" "${release_url}" "${published}" <<'PY'
import json
import os
import re
import sys
from urllib.parse import quote

dist, version, tag, base, release_url, published = sys.argv[1:7]

sums_path = os.path.join(dist, "SHA256SUMS.txt")
if not os.path.isfile(sums_path):
    raise SystemExit("SHA256SUMS.txt not found in dist directory")

hashes = {}
with open(sums_path, encoding="utf-8") as fh:
    for raw in fh:
        line = raw.strip()
        if not line:
            continue
        m = re.match(r"^([0-9a-fA-F]{64})\s+\*?(.+)$", line)
        if not m:
            raise SystemExit(f"invalid SHA256SUMS.txt line: {line!r}")
        hashes[m.group(2)] = m.group(1).lower()

assets = []
for name in sorted(os.listdir(dist)):
    if name == "SHA256SUMS.txt":
        continue
    path = os.path.join(dist, name)
    if not os.path.isfile(path):
        continue
    digest = hashes.get(name)
    if digest is None:
        raise SystemExit(f"missing checksum for {name}")
    assets.append({
        "name": name,
        "size": os.path.getsize(path),
        "sha256": digest,
        "url": f"{base}/{quote(name)}",
    })

if not assets:
    raise SystemExit("dist directory has no release assets")

manifest = {
    "schema_version": 1,
    "channel": "stable",
    "version": version.lstrip("vV"),
    "tag": tag,
    "release_url": release_url,
    "published_at": published,
    "checksums_url": f"{base}/SHA256SUMS.txt",
    "assets": assets,
}
json.dump(manifest, sys.stdout, ensure_ascii=False, indent=2)
sys.stdout.write("\n")
PY
}

upload_assets() {
  local dist="$1" bucket="$2" prefix="$3" f name ct
  [[ -d "${dist}" ]] || fail "dist directory not found: ${dist}"
  require_aws
  shopt -s nullglob
  local uploaded=0
  for f in "${dist}"/*; do
    [[ -f "${f}" ]] || continue
    name="$(basename "${f}")"
    ct="$(content_type_for "${name}")"
    aws s3 cp "${f}" "s3://${bucket}/${prefix}/${name}" \
      --endpoint-url "${R2_ENDPOINT}" \
      --content-type "${ct}" \
      --cache-control "public, max-age=31536000, immutable" \
      --only-show-errors
    uploaded=$((uploaded + 1))
  done
  shopt -u nullglob
  [[ "${uploaded}" -gt 0 ]] || fail "dist directory has no files to upload"
}

publish_assets() {
  local dist="$1" tag="$2" bucket="$3"
  upload_assets "${dist}" "${bucket}" "releases/${tag}"
}

publish_stable() {
  local dist="$1" version="$2" tag="$3" bucket="$4"
  local public_base="${R2_PUBLIC_BASE:-https://r2.mysonar.app}"
  public_base="${public_base%/}"
  local base="${public_base}/releases/${tag}"
  publish_assets "${dist}" "${tag}" "${bucket}"
  local tmp
  tmp="$(mktemp "${TMPDIR:-/tmp}/sonar-manifest.XXXXXX")"
  trap 'rm -f "$tmp"' RETURN
  render_manifest "${dist}" "${version}" "${tag}" "${base}" "${R2_RELEASE_URL:-}" "${R2_PUBLISHED_AT:-}" > "${tmp}"
  aws s3 cp "${tmp}" "s3://${bucket}/releases/latest.json" \
    --endpoint-url "${R2_ENDPOINT}" \
    --content-type "application/json" \
    --cache-control "public, max-age=30, must-revalidate" \
    --only-show-errors
  rm -f "${tmp}"
  trap - RETURN
}

publish_site() {
  local site="$1" bucket="$2"
  [[ -d "${site}/builds" ]] || fail "alpha site builds directory not found: ${site}/builds"
  [[ -f "${site}/alphas.json" ]] || fail "alpha site alphas.json not found"
  require_aws
  aws s3 sync "${site}/builds" "s3://${bucket}/alpha/builds" \
    --endpoint-url "${R2_ENDPOINT}" \
    --delete \
    --cache-control "public, max-age=31536000, immutable" \
    --only-show-errors
  aws s3 cp "${site}/alphas.json" "s3://${bucket}/alpha/alphas.json" \
    --endpoint-url "${R2_ENDPOINT}" \
    --content-type "application/json" \
    --cache-control "public, max-age=30, must-revalidate" \
    --only-show-errors
  if [[ -f "${site}/index.html" ]]; then
    aws s3 cp "${site}/index.html" "s3://${bucket}/alpha/index.html" \
      --endpoint-url "${R2_ENDPOINT}" \
      --content-type "text/html; charset=utf-8" \
      --cache-control "public, max-age=60, must-revalidate" \
      --only-show-errors
  fi
}

publish_media() {
  local dir="${1%/}" bucket="$2" f rel ct
  [[ -d "${dir}" ]] || fail "media directory not found: ${dir}"
  require_aws
  local uploaded=0
  while IFS= read -r -d '' f; do
    rel="${f#${dir}/}"
    ct="$(content_type_for "${f}")"
    aws s3 cp "${f}" "s3://${bucket}/website/media/${rel}" \
      --endpoint-url "${R2_ENDPOINT}" \
      --content-type "${ct}" \
      --cache-control "public, max-age=31536000, immutable" \
      --only-show-errors
    uploaded=$((uploaded + 1))
  done < <(find "${dir}" -type f -print0)
  [[ "${uploaded}" -gt 0 ]] || fail "media directory has no files to upload"
}

case "${1:-}" in
  manifest)
    [[ $# -ge 5 && $# -le 7 ]] || { usage >&2; exit 2; }
    render_manifest "$2" "$3" "$4" "$5" "${6:-}" "${7:-}"
    ;;
  publish-assets)
    [[ $# -eq 4 ]] || { usage >&2; exit 2; }
    publish_assets "$2" "$3" "$4"
    ;;
  publish-stable)
    [[ $# -eq 5 ]] || { usage >&2; exit 2; }
    publish_stable "$2" "$3" "$4" "$5"
    ;;
  publish-site)
    [[ $# -eq 3 ]] || { usage >&2; exit 2; }
    publish_site "$2" "$3"
    ;;
  publish-media)
    [[ $# -eq 3 ]] || { usage >&2; exit 2; }
    publish_media "$2" "$3"
    ;;
  -h|--help|help)
    usage
    ;;
  *)
    usage >&2
    exit 2
    ;;
esac

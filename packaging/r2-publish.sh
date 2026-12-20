#!/usr/bin/env bash
set -euo pipefail

# Publish website static media to Cloudflare R2 (S3-compatible) for CDN delivery.
#
# Commands:
#   r2-publish.sh publish-media <media-dir> <bucket>
#
# Upload commands read R2_ENDPOINT (required). They shell out to the AWS CLI
# with R2_ACCESS_KEY_ID / R2_SECRET_ACCESS_KEY configured as AWS credentials.

usage() {
  cat <<'EOF'
Usage:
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

publish_media() {
  local dir="${1%/}" bucket="$2" f rel ct
  [[ -d "${dir}" ]] || fail "media directory not found: ${dir}"
  require_aws
  local uploaded=0
  while IFS= read -r -d '' f; do
    rel="${f#${dir}/}"
    ct="$(content_type_for "${f}")"
    aws s3 cp "${f}" "s3://${bucket}/media/${rel}" \
      --endpoint-url "${R2_ENDPOINT}" \
      --content-type "${ct}" \
      --cache-control "public, max-age=31536000, immutable" \
      --only-show-errors
    uploaded=$((uploaded + 1))
  done < <(find "${dir}" -type f -print0)
  [[ "${uploaded}" -gt 0 ]] || fail "media directory has no files to upload"
}

case "${1:-}" in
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

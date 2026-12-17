#!/usr/bin/env bash
set -euo pipefail

usage() {
  cat <<'EOF'
Usage:
  alpha-index.sh render < releases.json

`render` converts a slurped GitHub Releases API response into alphas.json.
Alpha builds are now published to GitHub Pages by alpha-site.sh; this script
is kept for reading legacy release lists and for its tests.
EOF
}

render_file() {
  local input="$1"
  python3 - "$input" <<'PY'
import datetime
import json
import os
import sys

with open(sys.argv[1], encoding="utf-8") as fh:
    pages = json.load(fh)
if not isinstance(pages, list):
    raise SystemExit("GitHub releases response must be an array of pages")

releases = []
for page in pages:
    if not isinstance(page, list):
        raise SystemExit("each GitHub releases page must be an array")
    releases.extend(page)

alphas = []
for release in releases:
    if not isinstance(release, dict):
        continue
    tag = str(release.get("tag_name") or "")
    if release.get("draft") is not False or release.get("prerelease") is not True:
        continue
    if "-alpha." not in tag.lower():
        continue

    assets = []
    for asset in release.get("assets") or []:
        if not isinstance(asset, dict):
            continue
        name = str(asset.get("name") or "")
        url = str(asset.get("browser_download_url") or "")
        if not name or not url:
            continue
        size = asset.get("size")
        if not isinstance(size, int):
            size = 0
        assets.append({
            "name": name,
            "size": size,
            "browser_download_url": url,
        })

    alphas.append({
        "tag_name": tag,
        "html_url": str(release.get("html_url") or ""),
        "draft": False,
        "prerelease": True,
        "published_at": release.get("published_at"),
        "assets": assets,
    })

source_epoch = os.environ.get("SOURCE_DATE_EPOCH", "").strip()
if source_epoch:
    generated = datetime.datetime.fromtimestamp(
        int(source_epoch), tz=datetime.timezone.utc
    )
else:
    generated = datetime.datetime.now(datetime.timezone.utc)
generated = generated.replace(microsecond=0).isoformat().replace("+00:00", "Z")

json.dump({
    "schema_version": 1,
    "generated_at": generated,
    "releases": alphas,
}, sys.stdout, ensure_ascii=False, separators=(",", ":"))
sys.stdout.write("\n")
PY
}

render_stdin() {
  local input
  input="$(mktemp)"
  cat > "$input"
  render_file "$input"
  rm -f "$input"
}

case "${1:-}" in
  render)
    render_stdin
    ;;
  -h|--help|help)
    usage
    ;;
  *)
    usage >&2
    exit 2
    ;;
esac

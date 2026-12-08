#!/usr/bin/env bash
set -euo pipefail

REPO="${GITHUB_REPOSITORY:-11ucas/Sonar}"
INDEX_TAG="${SONAR_ALPHA_INDEX_TAG:-alpha-index}"
INDEX_ASSET="${SONAR_ALPHA_INDEX_ASSET:-alphas.json}"
INDEX_URL="${SONAR_ALPHA_INDEX_URL:-https://github.com/${REPO}/releases/download/${INDEX_TAG}/${INDEX_ASSET}}"

usage() {
  cat <<'EOF'
Usage:
  alpha-index.sh render < releases.json
  alpha-index.sh publish

`render` turns the slurped GitHub Releases API response into alphas.json.
`publish` refreshes every Alpha release, writes the index to the fixed
`alpha-index` prerelease, and verifies the public download.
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

publish() {
  work="$(mktemp -d)"
  trap 'rm -rf "$work"' EXIT

  gh api --paginate --slurp "repos/${REPO}/releases?per_page=100" > "$work/releases.json"
  render_file "$work/releases.json" > "$work/alphas.json"

  if gh release view "$INDEX_TAG" --repo "$REPO" >/dev/null 2>&1; then
    gh release edit "$INDEX_TAG" --repo "$REPO" --prerelease --latest=false
  else
    gh release create "$INDEX_TAG" \
      --repo "$REPO" \
      --target main \
      --prerelease \
      --latest=false \
      --title "Sonar Alpha build index" \
      --notes "Machine-readable index of Sonar Alpha builds. Do not install this release."
  fi

  gh release upload "$INDEX_TAG" "$work/alphas.json#${INDEX_ASSET}" --repo "$REPO" --clobber

  local attempt
  for attempt in $(seq 1 15); do
    if curl -fsSL --connect-timeout 10 --max-time 30 "$INDEX_URL" -o "$work/downloaded.json" &&
      cmp -s "$work/alphas.json" "$work/downloaded.json"; then
      echo "published ${INDEX_URL}"
      return
    fi
    sleep 2
  done

  echo "uploaded ${INDEX_ASSET}, but ${INDEX_URL} did not return the new manifest" >&2
  exit 1
}

case "${1:-publish}" in
  render)
    render_stdin
    ;;
  publish)
    publish
    ;;
  -h|--help|help)
    usage
    ;;
  *)
    usage >&2
    exit 2
    ;;
esac

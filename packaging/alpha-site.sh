#!/usr/bin/env bash
set -euo pipefail

# Publish Alpha builds to a static site directory pushed to the alpha-builds
# branch. GitHub Pages serves the download page, while artifacts and
# alphas.json are served from GitHub raw URLs on that branch.
#
# Site layout:
#   builds/<slug>/<sha>/<artifacts...>
#   builds/<slug>/<sha>/build.json   (machine-readable build metadata)
#   alphas.json                      (index consumed by the desktop updater)
#   index.html                       (human-readable download page)

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

usage() {
  cat <<'EOF'
Usage:
  alpha-site.sh publish <dist-dir> <site-dir> <base-url> <meta.json>
  alpha-site.sh index <site-dir> <base-url>
  alpha-site.sh prune <site-dir> <keep-per-slug>
EOF
}

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

normalize_base() {
  local base="$1"
  [[ -n "${base}" ]] || fail "base URL must not be empty"
  printf '%s' "${base%/}"
}

prune_site() {
  local site="$1"
  local keep="$2"
  [[ "${keep}" =~ ^[0-9]+$ ]] || fail "keep must be a number"
  python3 - "${site}" "${keep}" <<'PY'
import glob
import json
import os
import sys

site, keep = sys.argv[1], int(sys.argv[2])
for slug_dir in sorted(glob.glob(os.path.join(site, "builds", "*"))):
    if not os.path.isdir(slug_dir):
        continue
    builds = []
    for build in sorted(glob.glob(os.path.join(slug_dir, "*"))):
        meta_path = os.path.join(build, "build.json")
        if not os.path.isfile(meta_path):
            continue
        try:
            with open(meta_path, encoding="utf-8") as fh:
                meta = json.load(fh)
        except (OSError, ValueError):
            continue
        builds.append((str(meta.get("published_at") or ""), build))
    builds.sort(reverse=True)
    for _, old in builds[keep:]:
        print(old)
PY
}

render_index() {
  local site="$1"
  local base="$2"
  SOURCE_DATE_EPOCH="${SOURCE_DATE_EPOCH:-}" python3 - "${site}" "${base}" <<'PY'
import datetime
import glob
import html
import json
import os
import sys
from urllib.parse import unquote, urlparse

site, base = sys.argv[1], sys.argv[2]

# When the alpha-builds branch is checked out sparsely for publishing, old
# build directories only contain build.json. Keep their asset metadata from
# the previous index so links and sizes survive the rewrite.
old_assets = {}
old_index = os.path.join(site, "alphas.json")
if os.path.isfile(old_index):
    try:
        with open(old_index, encoding="utf-8") as fh:
            previous = json.load(fh)
    except (OSError, ValueError):
        previous = {}
    for release in previous.get("releases") or []:
        for asset in release.get("assets") or []:
            name = str(asset.get("name") or "")
            raw_url = str(asset.get("browser_download_url") or "")
            if not name or not raw_url:
                continue
            path = urlparse(raw_url).path
            marker = "/builds/"
            idx = path.rfind(marker)
            if idx < 0:
                continue
            parts = [unquote(part) for part in path[idx + len(marker):].split("/")]
            if len(parts) != 3:
                continue
            slug, sha, asset_name = parts
            if asset_name != name:
                continue
            old_assets.setdefault((slug, sha), {})[name] = int(asset.get("size") or 0)

releases = []
rows = []
for build_dir in sorted(glob.glob(os.path.join(site, "builds", "*", "*"))):
    meta_path = os.path.join(build_dir, "build.json")
    if not os.path.isfile(meta_path):
        continue
    try:
        with open(meta_path, encoding="utf-8") as fh:
            meta = json.load(fh)
    except (OSError, ValueError):
        continue

    slug = str(meta.get("slug") or "")
    sha = str(meta.get("sha") or "")
    version = str(meta.get("version") or "")
    tag = str(meta.get("tag") or "")
    published = str(meta.get("published_at") or "")
    branch = str(meta.get("branch") or slug)
    html_url = str(meta.get("html_url") or "") or f"{base}/index.html"
    rel_dir = f"builds/{slug}/{sha}"

    asset_sizes = {}
    for name in sorted(os.listdir(build_dir)):
        path = os.path.join(build_dir, name)
        if not os.path.isfile(path) or name == "build.json":
            continue
        asset_sizes[name] = os.path.getsize(path)
    for name, size in old_assets.get((slug, sha), {}).items():
        asset_sizes.setdefault(name, size)
    assets = [
        {
            "name": name,
            "size": size,
            "browser_download_url": f"{base}/{rel_dir}/{name}",
        }
        for name, size in sorted(asset_sizes.items())
    ]

    releases.append({
        "tag_name": tag,
        "html_url": html_url,
        "draft": False,
        "prerelease": True,
        "published_at": published,
        "assets": assets,
    })

    links = " · ".join(
        f'<a href="{html.escape(a["browser_download_url"], quote=True)}">'
        f'{html.escape(a["name"])}</a>'
        for a in assets
    )
    rows.append(
        "<article class='build'>"
        f"<h2>{html.escape(tag)}</h2>"
        f"<p class='meta'>{html.escape(branch)} · {html.escape(sha)} · "
        f"{html.escape(published)} · "
        f"<a href='{html.escape(html_url, quote=True)}'>PR / source</a></p>"
        f"<p class='links'>{links}</p>"
        "</article>"
    )

source_epoch = os.environ.get("SOURCE_DATE_EPOCH", "").strip()
if source_epoch:
    generated = datetime.datetime.fromtimestamp(
        int(source_epoch), tz=datetime.timezone.utc
    )
else:
    generated = datetime.datetime.now(datetime.timezone.utc)
generated = generated.replace(microsecond=0).isoformat().replace("+00:00", "Z")

with open(os.path.join(site, "alphas.json"), "w", encoding="utf-8") as fh:
    json.dump({
        "schema_version": 1,
        "generated_at": generated,
        "releases": releases,
    }, fh, ensure_ascii=False, separators=(",", ":"))
    fh.write("\n")

body = "\n".join(rows) if rows else "<p>No Alpha builds published yet.</p>"
page = f"""<!doctype html>
<html lang="zh-CN">
<head>
  <meta charset="utf-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1" />
  <title>Sonar Alpha 构建下载</title>
  <style>
    :root {{ color-scheme: dark; --fg:#e8e8ea; --muted:#9a9aa3; --line:#2c2c34; --accent:#ff8833; }}
    body {{ margin:0; background:#111116; color:var(--fg); font:15px/1.6 ui-monospace,SFMono-Regular,Menlo,monospace; }}
    main {{ max-width:900px; margin:0 auto; padding:40px 20px 80px; }}
    a {{ color:var(--accent); }}
    h1 {{ font-size:24px; margin:0 0 8px; }}
    .intro {{ color:var(--muted); margin:0 0 32px; }}
    .build {{ border-top:1px solid var(--line); padding:20px 0; }}
    .build h2 {{ font-size:16px; margin:0 0 6px; }}
    .meta {{ color:var(--muted); font-size:13px; margin:0 0 10px; }}
    .links {{ word-break:break-word; margin:0; }}
    .links a {{ margin-right:4px; }}
  </style>
</head>
<body>
  <main>
    <h1>Sonar Alpha 构建</h1>
    <p class="intro">
      这些是功能分支的测试构建，不保证稳定；正式版只在
      <a href="https://github.com/11ucas/Sonar/releases">GitHub Releases</a> 发布。
      应用「关于」页也从这里读取最新构建列表。
    </p>
    {body}
  </main>
</body>
</html>
"""
with open(os.path.join(site, "index.html"), "w", encoding="utf-8") as fh:
    fh.write(page)
PY
}

publish_site() {
  local dist="$1"
  local site="$2"
  local base="$3"
  local meta="$4"
  base="$(normalize_base "${base}")"

  [[ -d "${dist}" ]] || fail "dist directory not found: ${dist}"
  [[ -f "${meta}" ]] || fail "metadata file not found: ${meta}"

  local slug sha
  slug="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1], encoding="utf-8"))["slug"])' "${meta}")"
  sha="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1], encoding="utf-8"))["sha"])' "${meta}")"
  [[ "${slug}" =~ ^[a-z0-9-]+$ ]] || fail "invalid slug: ${slug}"
  [[ "${sha}" =~ ^[0-9a-f]+$ ]] || fail "invalid sha: ${sha}"

  local target="${site}/builds/${slug}/${sha}"
  mkdir -p "${target}"
  local f
  shopt -s nullglob
  for f in "${dist}"/*; do
    [[ -f "${f}" ]] || continue
    cp "${f}" "${target}/"
  done
  shopt -u nullglob
  cp "${meta}" "${target}/build.json"

  local old
  while IFS= read -r old; do
    [[ -n "${old}" ]] && rm -rf "${old}"
  done < <(prune_site "${site}" 2)

  render_index "${site}" "${base}"
}

case "${1:-}" in
  publish)
    [[ $# -eq 5 ]] || { usage >&2; exit 2; }
    publish_site "$2" "$3" "$4" "$5"
    ;;
  index)
    [[ $# -eq 3 ]] || { usage >&2; exit 2; }
    render_index "$2" "$(normalize_base "$3")"
    ;;
  prune)
    [[ $# -eq 3 ]] || { usage >&2; exit 2; }
    while IFS= read -r old; do
      [[ -n "${old}" ]] && rm -rf "${old}"
    done < <(prune_site "$2" "$3")
    ;;
  -h|--help|help)
    usage
    ;;
  *)
    usage >&2
    exit 2
    ;;
esac

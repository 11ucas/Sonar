#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$ROOT/packaging/alpha-site.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
BASE="https://11ucas.github.io/Sonar/alpha/"

make_meta() {
  local out="$1" slug="$2" sha="$3" published="$4"
  python3 - "${out}" "${slug}" "${sha}" "${published}" <<'PY'
import json
import sys
out, slug, sha, published = sys.argv[1:5]
with open(out, "w", encoding="utf-8") as fh:
    json.dump({
        "slug": slug,
        "sha": sha,
        "version": f"0.4.7-alpha.{slug}.{sha}",
        "tag": f"v0.4.7-alpha.{slug}.{sha}",
        "branch": f"feat/{slug}",
        "published_at": published,
        "html_url": f"https://github.com/11ucas/Sonar/pull/1",
    }, fh)
PY
}

make_dist() {
  local dir="$1"
  mkdir -p "${dir}"
  printf 'dmg' > "${dir}/Sonar-0.4.7-alpha.demo.abc1234-darwin-arm64.dmg"
  printf 'zip' > "${dir}/Sonar-0.4.7-alpha.demo.abc1234-darwin-arm64.zip"
  printf 'tar' > "${dir}/sonar-0.4.7-alpha.demo.abc1234-linux-amd64.tar.gz"
  printf 'exe' > "${dir}/Sonar-0.4.7-alpha.demo.abc1234-windows-amd64-setup.exe"
  printf 'apk' > "${dir}/Sonar-0.4.7-alpha.demo.abc1234-android.apk"
  printf 'sums' > "${dir}/SHA256SUMS.txt"
}

make_dist "$tmp/dist"
make_meta "$tmp/meta.json" demo abc1234 2026-12-16T00:00:00Z
SOURCE_DATE_EPOCH=0 "$SCRIPT" publish "$tmp/dist" "$tmp/site" "$BASE" "$tmp/meta.json"

[[ -f "$tmp/site/builds/demo/abc1234/SHA256SUMS.txt" ]] || fail "artifacts not staged"
[[ -f "$tmp/site/builds/demo/abc1234/build.json" ]] || fail "metadata not staged"

python3 - "$tmp/site" <<'PY'
import json
import os
import sys

site = sys.argv[1]
with open(os.path.join(site, "alphas.json"), encoding="utf-8") as fh:
    manifest = json.load(fh)
assert manifest["schema_version"] == 1
assert manifest["generated_at"] == "1970-01-01T00:00:00Z"
assert len(manifest["releases"]) == 1
rel = manifest["releases"][0]
assert rel["tag_name"] == "v0.4.7-alpha.demo.abc1234"
assert rel["prerelease"] is True and rel["draft"] is False
names = sorted(a["name"] for a in rel["assets"])
assert names == [
    "SHA256SUMS.txt",
    "Sonar-0.4.7-alpha.demo.abc1234-android.apk",
    "Sonar-0.4.7-alpha.demo.abc1234-darwin-arm64.dmg",
    "Sonar-0.4.7-alpha.demo.abc1234-darwin-arm64.zip",
    "Sonar-0.4.7-alpha.demo.abc1234-windows-amd64-setup.exe",
    "sonar-0.4.7-alpha.demo.abc1234-linux-amd64.tar.gz",
]
for asset in rel["assets"]:
    assert asset["browser_download_url"].startswith(
        "https://11ucas.github.io/Sonar/alpha/builds/demo/abc1234/"
    ), asset
    assert asset["size"] > 0
PY

grep -q 'v0.4.7-alpha.demo.abc1234' "$tmp/site/index.html" || fail "index.html missing build"
grep -q 'GitHub Releases' "$tmp/site/index.html" || fail "index.html missing stable note"

# Adding older/newer builds of two slugs must prune to the newest two per slug.
make_meta "$tmp/meta2.json" demo deadbee 2026-12-17T00:00:00Z
"$SCRIPT" publish "$tmp/dist" "$tmp/site" "$BASE" "$tmp/meta2.json"
make_meta "$tmp/meta3.json" other cafebeef 2026-12-15T00:00:00Z
"$SCRIPT" publish "$tmp/dist" "$tmp/site" "$BASE" "$tmp/meta3.json"
make_meta "$tmp/meta4.json" demo feedface 2026-12-14T00:00:00Z
"$SCRIPT" publish "$tmp/dist" "$tmp/site" "$BASE" "$tmp/meta4.json"

[[ -d "$tmp/site/builds/demo/abc1234" ]] || fail "newer demo build missing"
[[ -d "$tmp/site/builds/demo/deadbee" ]] || fail "newest demo build missing"
[[ ! -d "$tmp/site/builds/demo/feedface" ]] || fail "old demo build not pruned"
[[ -d "$tmp/site/builds/other/cafebeef" ]] || fail "other slug build missing"

python3 - "$tmp/site/alphas.json" <<'PY'
import json
import sys
with open(sys.argv[1], encoding="utf-8") as fh:
    manifest = json.load(fh)
tags = {r["tag_name"] for r in manifest["releases"]}
assert tags == {
    "v0.4.7-alpha.demo.deadbee",
    "v0.4.7-alpha.demo.abc1234",
    "v0.4.7-alpha.other.cafebeef",
}, tags
PY

# Sparse checkout only materializes build.json for existing builds. The index
# command must preserve their asset lists and sizes from the previous manifest.
sparse="$tmp/sparse"
mkdir -p "$sparse/builds/demo/abc1234" "$sparse/builds/demo/deadbee" "$sparse/builds/other/cafebeef"
cp "$tmp/site/builds/demo/abc1234/build.json" "$sparse/builds/demo/abc1234/"
cp "$tmp/site/builds/demo/deadbee/build.json" "$sparse/builds/demo/deadbee/"
cp "$tmp/site/builds/other/cafebeef/build.json" "$sparse/builds/other/cafebeef/"
cp "$tmp/site/alphas.json" "$sparse/alphas.json"
NEW_BASE="https://raw.githubusercontent.com/11ucas/Sonar/alpha-builds"
SOURCE_DATE_EPOCH=0 "$SCRIPT" index "$sparse" "$NEW_BASE"
python3 - "$sparse" "$NEW_BASE" <<'PY'
import json
import os
import sys

site, base = sys.argv[1:3]
with open(os.path.join(site, "alphas.json"), encoding="utf-8") as fh:
    manifest = json.load(fh)
assert len(manifest["releases"]) == 3, manifest
for rel in manifest["releases"]:
    assets = rel["assets"]
    assert sorted(a["name"] for a in assets) == [
        "SHA256SUMS.txt",
        "Sonar-0.4.7-alpha.demo.abc1234-android.apk",
        "Sonar-0.4.7-alpha.demo.abc1234-darwin-arm64.dmg",
        "Sonar-0.4.7-alpha.demo.abc1234-darwin-arm64.zip",
        "Sonar-0.4.7-alpha.demo.abc1234-windows-amd64-setup.exe",
        "sonar-0.4.7-alpha.demo.abc1234-linux-amd64.tar.gz",
    ], rel
    for asset in assets:
        assert asset["size"] > 0, asset
        assert asset["browser_download_url"].startswith(base + "/builds/"), asset
PY
grep -q "$NEW_BASE/builds/demo/abc1234/" "$sparse/index.html" || fail "sparse index.html missing rewritten links"

echo "ok"

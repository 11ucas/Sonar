#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$ROOT/packaging/preversion-site.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
BASE="https://raw.githubusercontent.com/11ucas/Sonar/preversion-builds"

make_meta() {
  local out="$1" tag="$2" sha="$3" published="$4"
  python3 - "${out}" "${tag}" "${sha}" "${published}" <<'PY'
import json
import sys
out, tag, sha, published = sys.argv[1:5]
with open(out, "w", encoding="utf-8") as fh:
    json.dump({
        "tag": tag,
        "version": tag.lstrip("v"),
        "sha": sha,
        "branch": "release/next",
        "published_at": published,
        "html_url": "https://github.com/11ucas/Sonar/pull/1",
    }, fh)
PY
}

make_dist() {
  local dir="$1" ver="$2"
  rm -rf "${dir}"
  mkdir -p "${dir}"
  printf 'dmg' > "${dir}/Sonar-${ver}-darwin-arm64.dmg"
  printf 'zip' > "${dir}/Sonar-${ver}-darwin-arm64.zip"
  printf 'tar' > "${dir}/sonar-${ver}-linux-amd64.tar.gz"
  printf 'exe' > "${dir}/Sonar-${ver}-windows-amd64-setup.exe"
  printf 'apk' > "${dir}/Sonar-${ver}-android.apk"
  printf 'sums' > "${dir}/SHA256SUMS.txt"
}

make_dist "$tmp/dist" "0.4.9-rc.abc1234"
make_meta "$tmp/meta1.json" "v0.4.9-rc.abc1234" "abc1234" "2026-12-20T00:00:00Z"
SOURCE_DATE_EPOCH=0 "$SCRIPT" publish "$tmp/dist" "$tmp/site" "$BASE" "$tmp/meta1.json" 2

[[ -f "$tmp/site/builds/v0.4.9-rc.abc1234/SHA256SUMS.txt" ]] || fail "artifacts not staged"
[[ -f "$tmp/site/builds/v0.4.9-rc.abc1234/build.json" ]] || fail "metadata not staged"

python3 - "$tmp/site" "$BASE" <<'PY'
import json
import os
import sys

site, base = sys.argv[1:3]
with open(os.path.join(site, "preversions.json"), encoding="utf-8") as fh:
    manifest = json.load(fh)
assert manifest["schema_version"] == 1
assert manifest["generated_at"] == "1970-01-01T00:00:00Z"
assert len(manifest["releases"]) == 1
rel = manifest["releases"][0]
assert rel["tag_name"] == "v0.4.9-rc.abc1234"
assert rel["prerelease"] is True and rel["draft"] is False
for asset in rel["assets"]:
    assert asset["browser_download_url"].startswith(base + "/builds/v0.4.9-rc.abc1234/"), asset
    assert asset["size"] > 0
PY

grep -q 'v0.4.9-rc.abc1234' "$tmp/site/index.html" || fail "index.html missing build"
grep -q 'GitHub Releases' "$tmp/site/index.html" || fail "index.html missing stable note"

# Adding two more builds with keep=2 must prune the oldest.
make_dist "$tmp/dist" "0.4.9-rc.deadbee"
make_meta "$tmp/meta2.json" "v0.4.9-rc.deadbee" "deadbee" "2026-12-21T00:00:00Z"
"$SCRIPT" publish "$tmp/dist" "$tmp/site" "$BASE" "$tmp/meta2.json" 2

make_dist "$tmp/dist" "0.4.9-rc.feedface"
make_meta "$tmp/meta3.json" "v0.4.9-rc.feedface" "feedface" "2026-12-22T00:00:00Z"
"$SCRIPT" publish "$tmp/dist" "$tmp/site" "$BASE" "$tmp/meta3.json" 2

[[ ! -d "$tmp/site/builds/v0.4.9-rc.abc1234" ]] || fail "oldest build not pruned"
[[ -d "$tmp/site/builds/v0.4.9-rc.deadbee" ]] || fail "second newest build missing"
[[ -d "$tmp/site/builds/v0.4.9-rc.feedface" ]] || fail "newest build missing"

# Sparse checkout only materializes build.json for existing builds.
sparse="$tmp/sparse"
mkdir -p "$sparse/builds/v0.4.9-rc.deadbee" "$sparse/builds/v0.4.9-rc.feedface"
cp "$tmp/site/builds/v0.4.9-rc.deadbee/build.json" "$sparse/builds/v0.4.9-rc.deadbee/"
cp "$tmp/site/builds/v0.4.9-rc.feedface/build.json" "$sparse/builds/v0.4.9-rc.feedface/"
cp "$tmp/site/preversions.json" "$sparse/preversions.json"
SOURCE_DATE_EPOCH=0 "$SCRIPT" index "$sparse" "$BASE"
python3 - "$sparse" <<'PY'
import json
import os
import sys

site = sys.argv[1]
with open(os.path.join(site, "preversions.json"), encoding="utf-8") as fh:
    manifest = json.load(fh)
tags = [r["tag_name"] for r in manifest["releases"]]
assert tags == ["v0.4.9-rc.feedface", "v0.4.9-rc.deadbee"], tags
for rel in manifest["releases"]:
    assert len(rel["assets"]) == 6, rel
    for asset in rel["assets"]:
        assert asset["size"] > 0, asset
PY

echo "ok"

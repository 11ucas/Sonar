#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$ROOT/packaging/alpha-index.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

cat > "$tmp/releases.json" <<'EOF'
[
  [
    {
      "tag_name": "v0.3.30-alpha.demo.abc1234",
      "html_url": "https://github.com/11ucas/Sonar/releases/tag/v0.3.30-alpha.demo.abc1234",
      "draft": false,
      "prerelease": true,
      "published_at": "2026-12-06T00:00:00Z",
      "assets": [
        {
          "name": "sonar-0.3.30-alpha.demo.abc1234-linux-amd64.tar.gz",
          "size": 1234,
          "browser_download_url": "https://example.test/demo"
        },
        {
          "name": "SHA256SUMS.txt",
          "size": 99,
          "browser_download_url": "https://example.test/sums"
        }
      ]
    },
    {
      "tag_name": "v0.3.30-alpha.draft.deadbee",
      "draft": true,
      "prerelease": true,
      "published_at": "2026-12-07T00:00:00Z",
      "assets": []
    },
    {
      "tag_name": "v0.3.30",
      "draft": false,
      "prerelease": false,
      "published_at": "2026-12-07T00:00:00Z",
      "assets": []
    },
    {
      "tag_name": "v0.3.30-beta.1",
      "draft": false,
      "prerelease": true,
      "published_at": "2026-12-07T00:00:00Z",
      "assets": []
    }
  ],
  [
    {
      "tag_name": "alpha-index",
      "draft": false,
      "prerelease": true,
      "published_at": "2026-12-07T00:00:00Z",
      "assets": []
    },
    {
      "tag_name": "v0.3.30-alpha.other.cafebabe",
      "draft": false,
      "prerelease": true,
      "published_at": "2026-12-05T00:00:00Z",
      "assets": [
        {
          "name": "Sonar-0.3.30-alpha.other.cafebabe-darwin-arm64.zip",
          "size": 5678,
          "browser_download_url": "https://example.test/other"
        }
      ]
    }
  ]
]
EOF

SOURCE_DATE_EPOCH=0 "$SCRIPT" render < "$tmp/releases.json" > "$tmp/alphas.json"

python3 - "$tmp/alphas.json" <<'PY'
import json
import sys

with open(sys.argv[1], encoding="utf-8") as fh:
    manifest = json.load(fh)

assert manifest["schema_version"] == 1
assert manifest["generated_at"] == "1970-01-01T00:00:00Z"
assert [r["tag_name"] for r in manifest["releases"]] == [
    "v0.3.30-alpha.demo.abc1234",
    "v0.3.30-alpha.other.cafebabe",
]

demo = manifest["releases"][0]
assert demo["draft"] is False
assert demo["prerelease"] is True
assert demo["assets"] == [
    {
        "name": "sonar-0.3.30-alpha.demo.abc1234-linux-amd64.tar.gz",
        "size": 1234,
        "browser_download_url": "https://example.test/demo",
    },
    {
        "name": "SHA256SUMS.txt",
        "size": 99,
        "browser_download_url": "https://example.test/sums",
    },
]
PY

echo "ok"

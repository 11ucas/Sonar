#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$ROOT/packaging/cleanup-alpha-releases.sh"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

cat > "$tmp/releases.json" <<'EOF'
[
  [
    {"tag_name": "v0.4.6", "draft": false, "prerelease": false},
    {"tag_name": "v0.4.7-alpha.demo.abc1234", "draft": false, "prerelease": true},
    {"tag_name": "alpha-index", "draft": false, "prerelease": true}
  ],
  [
    {"tag_name": "v0.4.7-beta.1", "draft": false, "prerelease": true},
    {"tag_name": "v0.4.5", "draft": false, "prerelease": false},
    {"tag_name": "v0.4.7-alpha.hidden.deadbee", "draft": true, "prerelease": true}
  ]
]
EOF

out="$("$SCRIPT" --from-file "$tmp/releases.json")"
grep -q 'Found 2 Alpha release' <<<"$out" || fail "wrong count: $out"
grep -q 'v0.4.7-alpha.demo.abc1234' <<<"$out" || fail "alpha tag missing"
grep -q 'alpha-index' <<<"$out" || fail "index tag missing"
if grep -q 'v0.4.6\|v0.4.5\|beta.1\|deadbee' <<<"$out"; then
  fail "stable, beta, or draft release selected"
fi
grep -q 'Dry run' <<<"$out" || fail "default must be a dry run"

echo "ok"

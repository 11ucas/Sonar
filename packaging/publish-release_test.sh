#!/usr/bin/env bash
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
SCRIPT="$ROOT/packaging/publish-release.sh"
WORKFLOW="$ROOT/.github/workflows/build-release.yml"

fail() {
  echo "FAIL: $*" >&2
  exit 1
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

mkdir -p "$tmp/bin"
cat > "$tmp/bin/gh" <<'EOF'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$GH_CALLS"
EOF
chmod +x "$tmp/bin/gh"

export GH_CALLS="$tmp/calls.log"
export GITHUB_REPOSITORY="11ucas/Sonar"
export PATH="$tmp/bin:$PATH"

"$SCRIPT" v0.4.10-rc.abc1234
grep -qxF "release edit v0.4.10-rc.abc1234 --repo 11ucas/Sonar --draft=false --prerelease=true --latest=false" "$GH_CALLS" \
  || fail "unexpected gh invocation: $(cat "$GH_CALLS")"

if "$SCRIPT" >/dev/null 2>&1; then
  fail "missing tag should fail"
fi

# Immutable releases reject asset uploads once published, so the Pre-version
# step must stay a draft while action-gh-release uploads assets and only then
# call the publish script.
awk '
  /^      - name:/ {
    in_step = ($0 ~ /Publish Preversion \(preversion only\)/)
  }
  in_step && /^          draft: true$/ { draft = 1 }
  in_step && /^          prerelease: true$/ { prerelease = 1 }
  END {
    if (!draft || !prerelease) {
      print "Publish Preversion must set draft: true and prerelease: true" > "/dev/stderr"
      exit 1
    }
  }
' "$WORKFLOW" || fail "Pre-version release must be created as a draft"

action_line="$(grep -n 'uses: softprops/action-gh-release@v2' "$WORKFLOW" | head -n 1 | cut -d: -f1)"
publish_line="$(grep -n 'packaging/publish-release.sh' "$WORKFLOW" | head -n 1 | cut -d: -f1)"
alpha_line="$(grep -n 'name: Publish Alpha site to GitHub Pages' "$WORKFLOW" | head -n 1 | cut -d: -f1)"
[[ -n "$action_line" && -n "$publish_line" && -n "$alpha_line" ]] \
  || fail "could not locate Pre-version release steps in workflow"
[[ "$publish_line" -gt "$action_line" && "$publish_line" -lt "$alpha_line" ]] \
  || fail "publish script must run after asset upload and before later steps"

echo "ok"

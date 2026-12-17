#!/usr/bin/env bash
set -euo pipefail

# Remove historical Alpha prereleases and the legacy alpha-index release from
# GitHub Releases. Stable releases are never touched.
#
# Usage:
#   ./packaging/cleanup-alpha-releases.sh                 # dry run
#   ./packaging/cleanup-alpha-releases.sh --apply         # delete for real
#   ./packaging/cleanup-alpha-releases.sh --from-file f   # test with saved API data

REPO="${GITHUB_REPOSITORY:-11ucas/Sonar}"
APPLY=0
FROM_FILE=""

while [[ $# -gt 0 ]]; do
  case "$1" in
    --apply)
      APPLY=1
      shift
      ;;
    --from-file)
      FROM_FILE="${2:-}"
      shift 2
      ;;
    -h|--help)
      echo "Usage: cleanup-alpha-releases.sh [--apply] [--from-file <releases.json>]"
      exit 0
      ;;
    *)
      echo "Unknown option: $1" >&2
      exit 1
      ;;
  esac
done

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

if [[ -n "${FROM_FILE}" ]]; then
  python3 - "${FROM_FILE}" <<'PY' > "$work/all-releases.json"
import json
import sys
with open(sys.argv[1], encoding="utf-8") as fh:
    data = json.load(fh)
if isinstance(data, list) and data and isinstance(data[0], list):
    data = [item for page in data for item in page]
json.dump(data, sys.stdout)
PY
else
  gh api --paginate --slurp "repos/${REPO}/releases?per_page=100" > "$work/all-releases.json"
fi

python3 - "$work/all-releases.json" > "$work/tags.txt" <<'PY'
import json
import re
import sys

with open(sys.argv[1], encoding="utf-8") as fh:
    releases = json.load(fh)
if isinstance(releases, list) and releases and isinstance(releases[0], list):
    releases = [item for page in releases for item in page]

stable = re.compile(r"^v[0-9]+\.[0-9]+\.[0-9]+$")
for rel in releases:
    if not isinstance(rel, dict) or rel.get("draft") is True:
        continue
    tag = str(rel.get("tag_name") or "")
    if rel.get("prerelease") is not True:
        continue
    if stable.match(tag):
        continue
    if "-alpha." in tag.lower() or tag == "alpha-index":
        print(tag)
PY

count="$(wc -l < "$work/tags.txt" | tr -d ' ')"
if [[ "${count}" == "0" ]]; then
  echo "No historical Alpha releases to clean."
  exit 0
fi

echo "Found ${count} Alpha release(s):"
sed 's/^/  /' "$work/tags.txt"

if [[ "${APPLY}" != "1" ]]; then
  echo "Dry run. Pass --apply to delete them (including their tags)."
  exit 0
fi

while IFS= read -r tag; do
  [[ -n "${tag}" ]] || continue
  echo "deleting ${tag}"
  gh release delete "${tag}" --repo "${REPO}" --cleanup-tag --yes
done < "$work/tags.txt"

echo "Deleted ${count} Alpha release(s)."

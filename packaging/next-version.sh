#!/usr/bin/env bash
set -euo pipefail

# Computes the next release version from VERSION file and existing git tags.
# Usage:
#   ./packaging/next-version.sh main
#   ./packaging/next-version.sh alpha <branch-name> <short-sha>
#   ./packaging/next-version.sh preversion <short-sha>

MODE="${1:-main}"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
BASE_VER="$(tr -d '[:space:]' < "${ROOT_DIR}/VERSION")"

if [[ ! "${BASE_VER}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "Invalid VERSION file content: ${BASE_VER}" >&2
  exit 1
fi

# Find latest stable vX.Y.Z tag (excluding prereleases containing '-').
LATEST_TAG="$(git -C "${ROOT_DIR}" tag -l 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | head -n 1 || true)"
LATEST_VER="${LATEST_TAG#v}"

ver_gt() {
  # Returns 0 if $1 > $2 using dot-separated numeric comparison.
  local IFS=.
  local a=($1) b=($2)
  for i in 0 1 2; do
    if (( 10#${a[i]} > 10#${b[i]} )); then return 0; fi
    if (( 10#${a[i]} < 10#${b[i]} )); then return 1; fi
  done
  return 1
}

NEXT_VER="${BASE_VER}"
if [[ -n "${LATEST_VER}" ]]; then
  if ver_gt "${BASE_VER}" "${LATEST_VER}"; then
    NEXT_VER="${BASE_VER}"
  else
    IFS=. read -r maj min pat <<< "${LATEST_VER}"
    NEXT_VER="${maj}.${min}.$((pat + 1))"
  fi
fi

case "${MODE}" in
  main)
    echo "${NEXT_VER}"
    ;;
  alpha)
    BRANCH="${2:-feat}"
    SHA="${3:-$(git -C "${ROOT_DIR}" rev-parse --short HEAD 2>/dev/null || echo dev)}"
    # Strip leading feat/ or fix/ and a trailing -YYYY-MM-DD so the date does not eat the slug.
    SLUG="${BRANCH#feat/}"
    SLUG="${SLUG#fix/}"
    SLUG="${SLUG%-[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]}"
    SLUG="$(echo "${SLUG}" | tr '[:upper:]' '[:lower:]' | sed -E 's/[^a-z0-9-]+/-/g; s/^-+//; s/-+$//; s/-+/-/g' | cut -c1-24)"
    [[ -z "${SLUG}" ]] && SLUG="feat"
    echo "${NEXT_VER}-alpha.${SLUG}.${SHA}"
    ;;
  preversion)
    SHA="${2:-$(git -C "${ROOT_DIR}" rev-parse --short HEAD 2>/dev/null || echo dev)}"
    SHA="$(echo "${SHA}" | tr '[:upper:]' '[:lower:]' | sed -E 's/[^a-z0-9]+//g' | cut -c1-12)"
    [[ -z "${SHA}" ]] && SHA="dev"
    echo "${NEXT_VER}-rc.${SHA}"
    ;;
  *)
    echo "Unknown mode: ${MODE} (expected main|alpha|preversion)" >&2
    exit 1
    ;;
esac

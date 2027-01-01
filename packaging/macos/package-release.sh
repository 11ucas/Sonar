#!/usr/bin/env bash
set -euo pipefail

# Packages macOS release artifacts for multiple architectures (default: arm64 and
# amd64) concurrently on a single macOS runner so Go/FSKit builds and Apple
# Notary Service waits overlap, while serializing hdiutil disk-image creation
# through SONAR_HDIUTIL_LOCK_DIR.
#
# Usage: ./packaging/macos/package-release.sh <version> [arch...]

VERSION="${1:?usage: $0 <version> [arch...]}"
shift || true

ARCHES=("$@")
if [[ "${#ARCHES[@]}" -eq 0 ]]; then
  ARCHES=(arm64 amd64)
fi

ROOT_DIR="$(cd "$(dirname "$0")/../.." && pwd)"
BUILD_SCRIPT="${SONAR_MACOS_BUILD_SCRIPT:-${ROOT_DIR}/packaging/macos/build-app.sh}"

if [[ "${SONAR_KEEP_DIST:-0}" != "1" ]]; then
  rm -rf "${ROOT_DIR}/dist"
fi

TMP_DIR="$(mktemp -d "${TMPDIR:-/tmp}/sonar-macos-release.XXXXXX")"
trap 'rm -rf "${TMP_DIR}"' EXIT

LOCK_DIR="${SONAR_HDIUTIL_LOCK_DIR:-${TMP_DIR}/hdiutil.lock}"

PIDS=()
LOGS=()

for arch in "${ARCHES[@]}"; do
  log_file="${TMP_DIR}/${arch}.log"
  LOGS+=("${log_file}")
  (
    export SONAR_HDIUTIL_LOCK_DIR="${LOCK_DIR}"
    "${BUILD_SCRIPT}" "${arch}" "${VERSION}"
  ) > "${log_file}" 2>&1 &
  PIDS+=("$!")
done

FAILED=0
idx=0
while [[ "${idx}" -lt "${#ARCHES[@]}" ]]; do
  arch="${ARCHES[${idx}]}"
  pid="${PIDS[${idx}]}"
  log_file="${LOGS[${idx}]}"
  status=0
  wait "${pid}" || status=$?
  echo "=== [darwin/${arch}] build output (exit=${status}) ==="
  if [[ -f "${log_file}" ]]; then
    cat "${log_file}"
  fi
  if [[ "${status}" -ne 0 ]]; then
    FAILED=1
  fi
  idx=$((idx + 1))
done

exit "${FAILED}"

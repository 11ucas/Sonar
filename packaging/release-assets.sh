#!/usr/bin/env bash
set -euo pipefail

# Lists or verifies the release asset filenames expected for the requested
# platform selection. Alpha builds only require selected platforms; preversion
# and stable releases always require every platform.
#
# Usage:
#   ./packaging/release-assets.sh list <version> <channel> <platforms>
#   ./packaging/release-assets.sh check <dist-dir> <version> <channel> <platforms>

usage() {
  cat <<'EOF'
Usage:
  release-assets.sh list <version> <channel> <platforms>
  release-assets.sh check <dist-dir> <version> <channel> <platforms>
EOF
}

fail() {
  echo "release-assets: $*" >&2
  exit 1
}

normalize_platforms() {
  local channel="$1" raw="$2" token lower selected=" " all=0 any=0 p out=""
  if [[ "${channel}" != "alpha" ]]; then
    echo "macos linux windows android"
    return 0
  fi
  raw="${raw//,/ }"
  for token in ${raw}; do
    lower="$(printf '%s' "${token}" | tr '[:upper:]' '[:lower:]')"
    case "${lower}" in
      all) all=1; any=1 ;;
      macos) selected="${selected}macos "; any=1 ;;
      linux) selected="${selected}linux "; any=1 ;;
      windows) selected="${selected}windows "; any=1 ;;
      android) selected="${selected}android "; any=1 ;;
      *) fail "unsupported platform: ${token}" ;;
    esac
  done
  if [[ "${any}" -eq 0 ]]; then
    fail "no platforms selected"
  fi
  if [[ "${all}" -eq 1 ]]; then
    echo "macos linux windows android"
    return 0
  fi
  for p in macos linux windows android; do
    case "${selected}" in
      *" ${p} "*) out="${out} ${p}" ;;
    esac
  done
  echo "${out# }"
}

list_files() {
  local version="$1" channel="$2" platforms="$3" platform selected_platforms
  [[ -n "${version}" ]] || fail "version is required"
  selected_platforms="$(normalize_platforms "${channel}" "${platforms}")"
  for platform in ${selected_platforms}; do
    case "${platform}" in
      macos)
        printf '%s\n' \
          "Sonar-${version}-darwin-arm64.dmg" \
          "Sonar-${version}-darwin-arm64.zip" \
          "Sonar-${version}-darwin-amd64.dmg" \
          "Sonar-${version}-darwin-amd64.zip"
        ;;
      linux)
        printf '%s\n' \
          "sonar-${version}-linux-amd64.tar.gz" \
          "sonar-${version}-linux-arm64.tar.gz"
        ;;
      windows)
        printf '%s\n' \
          "Sonar-${version}-windows-amd64-setup.exe" \
          "Sonar-${version}-windows-arm64-setup.exe" \
          "Sonar-${version}-windows-amd64.zip" \
          "Sonar-${version}-windows-arm64.zip"
        ;;
      android)
        printf '%s\n' "Sonar-${version}-android.apk"
        ;;
    esac
  done
}

mode="${1:-}"
case "${mode}" in
  list)
    [[ $# -eq 4 ]] || { usage >&2; exit 2; }
    list_files "$2" "$3" "$4"
    ;;
  check)
    [[ $# -eq 5 ]] || { usage >&2; exit 2; }
    dist="$2"
    [[ -d "${dist}" ]] || fail "dist directory not found: ${dist}"
    missing=0
    while IFS= read -r file; do
      if [[ ! -f "${dist}/${file}" ]]; then
        echo "release-assets: missing ${file}" >&2
        missing=1
      fi
    done < <(list_files "$3" "$4" "$5")
    if [[ "${missing}" -ne 0 ]]; then
      exit 1
    fi
    ;;
  -h|--help|help)
    usage
    ;;
  *)
    usage >&2
    exit 2
    ;;
esac

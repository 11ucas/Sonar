#!/usr/bin/env bash
set -euo pipefail

# Parses a PR comment command line for on-demand Alpha builds.
#
# Usage:
#   ./packaging/alpha-command.sh parse "$COMMENT_BODY"
#
# Finds the first line starting with /alpha (leading whitespace allowed),
# accepts macos/linux/windows/android (plus mac/darwin/win aliases) and "all",
# and prints the canonical comma-separated platform list to stdout.
# Exits non-zero with a human-readable message on stderr for invalid commands.

usage() {
  cat <<'EOF'
Usage:
  alpha-command.sh parse "<comment body>"

Supported commands (one per comment):
  /alpha macos
  /alpha windows
  /alpha linux
  /alpha android
  /alpha macos android
  /alpha all
EOF
}

trim() {
  local s="$1"
  s="${s#"${s%%[![:space:]]*}"}"
  s="${s%"${s##*[![:space:]]}"}"
  printf '%s' "${s}"
}

if [[ "${1:-}" != "parse" ]]; then
  usage >&2
  exit 2
fi
if [[ $# -lt 2 ]]; then
  echo "alpha-command: missing comment body" >&2
  exit 2
fi

body="$2"
command_line=""
while IFS= read -r raw || [[ -n "${raw}" ]]; do
  raw="${raw%$'\r'}"
  line="$(trim "${raw}")"
  if [[ "${line}" == "/alpha" || "${line}" == /alpha[[:space:]]* ]]; then
    command_line="${line}"
    break
  fi
done <<< "${body}"

if [[ -z "${command_line}" ]]; then
  echo "评论里没有找到以 /alpha 开头的命令行。" >&2
  exit 1
fi

args="${command_line#/alpha}"
args="${args//,/ }"
selected=" "
all=0
any=0
for token in ${args}; do
  lower="$(printf '%s' "${token}" | tr '[:upper:]' '[:lower:]')"
  case "${lower}" in
    all)
      all=1
      any=1
      ;;
    macos|mac|darwin)
      selected="${selected}macos "
      any=1
      ;;
    windows|win)
      selected="${selected}windows "
      any=1
      ;;
    linux)
      selected="${selected}linux "
      any=1
      ;;
    android)
      selected="${selected}android "
      any=1
      ;;
    *)
      echo "不支持的平台：${token}（可选：macos linux windows android all）" >&2
      exit 1
      ;;
  esac
done

if [[ "${any}" -eq 0 ]]; then
  echo "用法：/alpha macos|linux|windows|android|all（可同时指定多个平台）" >&2
  exit 1
fi

if [[ "${all}" -eq 1 ]]; then
  echo "macos,linux,windows,android"
  exit 0
fi

out=""
for platform in macos linux windows android; do
  case "${selected}" in
    *" ${platform} "*)
      if [[ -n "${out}" ]]; then
        out="${out},${platform}"
      else
        out="${platform}"
      fi
      ;;
  esac
done
echo "${out}"

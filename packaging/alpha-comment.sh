#!/usr/bin/env bash
set -euo pipefail

# Renders the PR comment for an on-demand Alpha build, listing only the
# platforms that were actually built.
#
# Usage:
#   ./packaging/alpha-comment.sh <repo> <tag> <version> <sha> <commit> <branch> <platforms> > comment.md

usage() {
  cat <<'EOF'
Usage:
  alpha-comment.sh <repo> <tag> <version> <sha> <commit> <branch> <platforms>
EOF
}

if [[ $# -ne 7 ]]; then
  usage >&2
  exit 2
fi

repo="$1"
tag="$2"
version="$3"
sha="$4"
commit="$5"
branch="$6"
platforms="$7"

has_platform() {
  case ",${platforms}," in
    *",$1,"*) return 0 ;;
    *) return 1 ;;
  esac
}

slug="$(printf '%s' "${version}" | sed -E 's/^[0-9]+\.[0-9]+\.[0-9]+-alpha\.([^.]+)\..*/\1/')"
if [[ -z "${slug}" || "${slug}" == "${version}" ]]; then
  echo "alpha-comment: cannot parse Alpha slug from version: ${version}" >&2
  exit 1
fi

page="https://mysonar.app/alpha/"
raw="https://raw.githubusercontent.com/${repo}/alpha-builds"
dl() { printf '%s/builds/%s/%s/%s' "${raw}" "${slug}" "${sha}" "$1"; }

printf '### Alpha 构建已发布：[`%s`](%s)\n\n' "${tag}" "${page}"
printf '下载页：%s（构建产物托管在 GitHub；正式版仍在 GitHub Releases 发布）\n\n' "${page}"
printf -- '- Branch: `%s` (`%s`)\n' "${branch}" "${sha}"
printf -- '- 构建平台：`%s`\n' "${platforms}"
printf -- '- 准出状态：PR 定向检查已通过（`/alpha` 按需触发）\n'

if has_platform macos; then
  printf -- '- macOS Apple Silicon (`arm64`): [`.dmg`](%s) · [`.zip`](%s)\n' "$(dl "Sonar-${version}-darwin-arm64.dmg")" "$(dl "Sonar-${version}-darwin-arm64.zip")"
  printf -- '- macOS Intel (`amd64`): [`.dmg`](%s) · [`.zip`](%s)\n' "$(dl "Sonar-${version}-darwin-amd64.dmg")" "$(dl "Sonar-${version}-darwin-amd64.zip")"
fi
if has_platform windows; then
  printf -- '- Windows (`amd64` / `arm64`): [`amd64-setup.exe`](%s) · [`arm64-setup.exe`](%s) · portable [`amd64.zip`](%s) · [`arm64.zip`](%s)\n' "$(dl "Sonar-${version}-windows-amd64-setup.exe")" "$(dl "Sonar-${version}-windows-arm64-setup.exe")" "$(dl "Sonar-${version}-windows-amd64.zip")" "$(dl "Sonar-${version}-windows-arm64.zip")"
fi
if has_platform linux; then
  printf -- '- Linux (`amd64` / `arm64`): [`amd64.tar.gz`](%s) · [`arm64.tar.gz`](%s)\n' "$(dl "sonar-${version}-linux-amd64.tar.gz")" "$(dl "sonar-${version}-linux-arm64.tar.gz")"
fi
if has_platform android; then
  printf -- '- Android 13+ (`arm64`, `x86_64`): [APK](%s)\n' "$(dl "Sonar-${version}-android.apk")"
fi
if has_platform macos; then
  printf '\nQuick install on macOS (no browser quarantine):\n```bash\ncurl -fsSL https://raw.githubusercontent.com/%s/%s/packaging/macos/install.sh | bash -s -- --version %s --base-url %s\n```\n' "${repo}" "${commit}" "${tag}" "${raw}"
fi

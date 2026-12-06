#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
output="${1:?expected an absolute output AAR path}"
tool_dir="$(dirname "$output")/tools"
mkdir -p "$tool_dir"
GOBIN="$tool_dir" go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
export PATH="$tool_dir:$PATH"
if [[ -z "${ANDROID_NDK_HOME:-}" ]]; then
  sdk="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-}}"
  export ANDROID_NDK_HOME="${sdk:?set ANDROID_HOME to the SDK directory}/ndk/28.2.13676358"
fi
gomobile bind -tags=sqlite_fts5 -target=android/arm64,android/amd64 -androidapi=33 -o "$output" ./cmd/mobile

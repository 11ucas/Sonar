#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
output="${1:-$PWD/ios/build/SonarCore.xcframework}"
mkdir -p "$(dirname "$output")"
tool_dir="$(dirname "$output")/tools"
mkdir -p "$tool_dir"
GOBIN="$tool_dir" go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
export PATH="$tool_dir:$PATH"
gomobile bind -tags=sqlite_fts5 -target=ios -o "$output" ./cmd/mobile

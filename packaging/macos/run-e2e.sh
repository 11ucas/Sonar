#!/usr/bin/env bash
# Package an ad-hoc macOS app bundle, run the core E2E suite against it, and
# verify native Spotlight search against an indexed APFS disk image.
# Shared by e2e.yml (standalone runs) and ci.yml (Release Gate consolidated run).
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/../.." && pwd)"
cd "$ROOT"
# shellcheck source=packaging/macos/hdiutil.sh
source "${ROOT}/packaging/macos/hdiutil.sh"

export CGO_ENABLED=0

SONAR_ALLOW_ADHOC=1 SONAR_APP_ONLY=1 ./packaging/macos/build-app.sh arm64 0.0.0-e2e
BIN="$PWD/dist/macos-arm64/Sonar.app/Contents/MacOS/sonar"
SONAR_E2E_BINARY="$BIN" go test -tags=e2e -v -count=1 ./tests/e2e/...

IMG="$(mktemp -u /tmp/sonar-spotlight-XXXXXX.dmg)"
VOL="/Volumes/SonarSpotlight"
cleanup() {
  hdiutil_retry detach "$VOL" -force >/dev/null 2>&1 || true
  rm -f "$IMG"
}
trap cleanup EXIT

hdiutil_retry create -size 64m -fs APFS -volname SonarSpotlight "$IMG"
hdiutil_retry attach "$IMG" -owners on
sudo mdutil -i on "$VOL"
sudo mdutil -E "$VOL"
sudo mdutil -s "$VOL"
SONAR_NATIVE_SEARCH_ROOT="$VOL" go test -v ./internal/search -run '^TestNativeSystemSearch$' -count=1

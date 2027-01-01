#!/usr/bin/env bash
# Build the iOS Go core xcframework, run packaging script tests, and execute the
# iOS simulator test suite. Shared by ci.yml's consolidated macos-native-tags
# job (when both macOS and iOS areas run) and standalone ios-unit-tests job.
#
# Pass --preboot to select/create the simulator and kick off `xcrun simctl boot`
# ahead of time (writing SONAR_IOS_SIMULATOR_ID to $GITHUB_ENV when available)
# so simulator cold boot overlaps with earlier macOS Go unit tests and E2E.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

resolve_simulator_id() {
  local device_id="${SONAR_IOS_SIMULATOR_ID:-}"
  if [[ -n "$device_id" ]]; then
    printf '%s\n' "$device_id"
    return 0
  fi

  device_id="$(xcrun simctl list devices available -j | python3 -c 'import json,sys; data=json.load(sys.stdin); devices=[d for r in sorted(data.get("devices", {}), reverse=True) for d in data["devices"][r] if d.get("isAvailable") and d.get("name", "").startswith("iPhone")]; print(devices[0]["udid"] if devices else "")')"
  if [[ -z "$device_id" ]]; then
    local runtime_id
    runtime_id="$(xcrun simctl list runtimes -j | python3 -c 'import json,sys; data=json.load(sys.stdin); runtimes=[r for r in data.get("runtimes", []) if r.get("isAvailable") and r.get("platform") == "iOS"]; print(runtimes[0]["identifier"] if runtimes else "")')"
    if [[ -z "$runtime_id" ]]; then
      echo "No available iOS simulator runtime found" >&2
      echo "Available runtimes:" >&2
      xcrun simctl list runtimes >&2 || true
      return 1
    fi
    device_id="$(xcrun simctl create "Sonar CI iPhone" "$runtime_id")"
  fi
  printf '%s\n' "$device_id"
}

if [[ "${1:-}" == "--preboot" ]]; then
  if ! DEVICE_ID="$(resolve_simulator_id)"; then
    echo "::notice::Could not pre-boot an iOS simulator; the iOS test step will retry simulator selection."
    exit 0
  fi
  echo "Pre-booting iOS simulator $DEVICE_ID"
  xcrun simctl boot "$DEVICE_ID" >/dev/null 2>&1 || true
  if [[ -n "${GITHUB_ENV:-}" ]]; then
    printf 'SONAR_IOS_SIMULATOR_ID=%s\n' "$DEVICE_ID" >> "$GITHUB_ENV"
  fi
  exit 0
fi

xcodebuild -version
xcrun simctl list devices available | head -20

# Pick and kick off simulator boot before building the Go core so cold boot
# overlaps with gomobile and Swift compilation even on standalone iOS runs.
DEVICE_ID="$(resolve_simulator_id)"
echo "Using simulator $DEVICE_ID"
xcrun simctl boot "$DEVICE_ID" >/dev/null 2>&1 &
BOOT_PID=$!

./ios/build-core_test.sh
./ios/package-ios_test.sh
case "$(uname -m)" in
  arm64) simulator_target="iossimulator/arm64" ;;
  x86_64) simulator_target="iossimulator/amd64" ;;
  *)
    wait "$BOOT_PID" 2>/dev/null || true
    echo "Unsupported macOS architecture for iOS simulator build: $(uname -m)" >&2
    exit 1
    ;;
esac
SONAR_IOS_GOMOBILE_TARGET="$simulator_target" ./ios/build-core.sh "$PWD/ios/build/SonarCore.xcframework"

wait "$BOOT_PID" 2>/dev/null || true

mkdir -p ios/build
xcodebuild test \
  -project ios/Sonar.xcodeproj \
  -scheme Sonar \
  -destination "platform=iOS Simulator,id=$DEVICE_ID" \
  -derivedDataPath ios/build/DerivedData \
  -resultBundlePath ios/build/Tests.xcresult \
  MARKETING_VERSION="$(cat VERSION)" \
  CODE_SIGNING_ALLOWED=NO 2>&1 | tee ios/build/ios-tests.log

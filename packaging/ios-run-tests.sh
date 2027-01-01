#!/usr/bin/env bash
# Build the iOS Go core xcframework, run packaging script tests, and execute the
# iOS simulator test suite. Shared by ci.yml's consolidated macos-native-tags
# job (when both macOS and iOS areas run) and standalone ios-unit-tests job.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

xcodebuild -version
xcrun simctl list devices available | head -20

./ios/build-core_test.sh
./ios/package-ios_test.sh
case "$(uname -m)" in
  arm64) simulator_target="iossimulator/arm64" ;;
  x86_64) simulator_target="iossimulator/amd64" ;;
  *)
    echo "Unsupported macOS architecture for iOS simulator build: $(uname -m)" >&2
    exit 1
    ;;
esac
SONAR_IOS_GOMOBILE_TARGET="$simulator_target" ./ios/build-core.sh "$PWD/ios/build/SonarCore.xcframework"

DEVICE_ID="$(xcrun simctl list devices available -j | python3 -c 'import json,sys; data=json.load(sys.stdin); devices=[d for r in sorted(data.get("devices", {}), reverse=True) for d in data["devices"][r] if d.get("isAvailable") and d.get("name", "").startswith("iPhone")]; print(devices[0]["udid"] if devices else "")')"
if [ -z "$DEVICE_ID" ]; then
  RUNTIME_ID="$(xcrun simctl list runtimes -j | python3 -c 'import json,sys; data=json.load(sys.stdin); runtimes=[r for r in data.get("runtimes", []) if r.get("isAvailable") and r.get("platform") == "iOS"]; print(runtimes[0]["identifier"] if runtimes else "")')"
  if [ -z "$RUNTIME_ID" ]; then
    echo "No available iOS simulator runtime found"
    echo "Available runtimes:"
    xcrun simctl list runtimes
    exit 1
  fi
  DEVICE_ID="$(xcrun simctl create "Sonar CI iPhone" "$RUNTIME_ID")"
fi

echo "Using simulator $DEVICE_ID"
mkdir -p ios/build
xcodebuild test \
  -project ios/Sonar.xcodeproj \
  -scheme Sonar \
  -destination "platform=iOS Simulator,id=$DEVICE_ID" \
  -derivedDataPath ios/build/DerivedData \
  -resultBundlePath ios/build/Tests.xcresult \
  MARKETING_VERSION="$(cat VERSION)" \
  CODE_SIGNING_ALLOWED=NO 2>&1 | tee ios/build/ios-tests.log

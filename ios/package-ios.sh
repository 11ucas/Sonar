#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# Archive the iOS app, export an App Store .ipa and upload it to TestFlight.
#
# Required environment:
#   SONAR_IOS_TEAM_ID             Apple Developer team ID
#   SONAR_IOS_PROFILE_NAME        App Store provisioning profile name
#   SONAR_APPSTORE_CONNECT_KEY_ID App Store Connect API key ID
#   SONAR_APPSTORE_CONNECT_ISSUER_ID  App Store Connect API issuer ID
# Optional:
#   SONAR_IOS_SIGNING_WORK_DIR    work directory containing asc/AuthKey.p8
#   MARKETING_VERSION             defaults to the root VERSION file; App Store
#                                 Connect versions are normalized to X.Y.Z
#   BUILD_NUMBER                  defaults to a UTC yyyymmddHHMMSS stamp
#   SONAR_IOS_SKIP_UPLOAD=1       export the .ipa without uploading

work_dir="${SONAR_IOS_SIGNING_WORK_DIR:-${RUNNER_TEMP:-/tmp}/sonar-ios-signing}"
archive_path="${work_dir}/Sonar.xcarchive"
export_path="${work_dir}/export"
api_key_path="${work_dir}/asc/AuthKey.p8"
team_id="${SONAR_IOS_TEAM_ID:?SONAR_IOS_TEAM_ID is required}"
profile_name="${SONAR_IOS_PROFILE_NAME:?SONAR_IOS_PROFILE_NAME is required}"
requested_version="${MARKETING_VERSION:-$(tr -d '[:space:]' < VERSION)}"
# App Store Connect requires CFBundleShortVersionString to be three
# period-separated integers. Pre-version builds carry a -rc.<sha> suffix that
# must not leak into the iOS marketing version; BUILD_NUMBER distinguishes them.
marketing_version="${requested_version%%-*}"
if [[ ! "${marketing_version}" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "Invalid MARKETING_VERSION for App Store Connect: ${requested_version}" >&2
  exit 1
fi
build_number="${BUILD_NUMBER:-$(date -u +%Y%m%d%H%M%S)}"

mkdir -p "${export_path}"
cat > "${work_dir}/ExportOptions.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>method</key><string>app-store-connect</string>
  <key>destination</key><string>export</string>
  <key>teamID</key><string>${team_id}</string>
  <key>signingStyle</key><string>manual</string>
  <key>provisioningProfiles</key>
  <dict><key>io.github.sonarapp.ios</key><string>${profile_name}</string></dict>
  <key>uploadSymbols</key><true/>
  <key>stripSwiftSymbols</key><true/>
</dict>
</plist>
PLIST

# Xcode validates the linked xcframework before running build phases, so build
# the Go core here instead of relying on the Xcode "Build Go Core" phase.
SONAR_IOS_GOMOBILE_TARGET="ios/arm64" ./ios/build-core.sh "$PWD/ios/build/SonarCore.xcframework"

xcodebuild archive \
  -project ios/Sonar.xcodeproj \
  -scheme Sonar \
  -configuration Release \
  -destination 'generic/platform=iOS' \
  -archivePath "${archive_path}" \
  DEVELOPMENT_TEAM="${team_id}" \
  CODE_SIGN_STYLE=Manual \
  CODE_SIGN_IDENTITY='Apple Distribution' \
  PROVISIONING_PROFILE_SPECIFIER="${profile_name}" \
  MARKETING_VERSION="${marketing_version}" \
  CURRENT_PROJECT_VERSION="${build_number}" \
  CODE_SIGNING_ALLOWED=YES

xcodebuild -exportArchive \
  -archivePath "${archive_path}" \
  -exportOptionsPlist "${work_dir}/ExportOptions.plist" \
  -exportPath "${export_path}" \
  -allowProvisioningUpdates

ipa="${export_path}/Sonar.ipa"
[[ -f "${ipa}" ]] || { echo "expected ${ipa}" >&2; exit 1; }

if [[ "${SONAR_IOS_SKIP_UPLOAD:-0}" == "1" ]]; then
  echo "Skipped upload; ipa: ${ipa}"
  exit 0
fi

: "${SONAR_APPSTORE_CONNECT_KEY_ID:?SONAR_APPSTORE_CONNECT_KEY_ID is required}"
: "${SONAR_APPSTORE_CONNECT_ISSUER_ID:?SONAR_APPSTORE_CONNECT_ISSUER_ID is required}"

altool_output_is_transient() {
  local lower
  lower="$(printf '%s' "$1" | tr '[:upper:]' '[:lower:]')"
  case "${lower}" in
    *"timed out"*|*"timeout"*|*"nsurlerrordomain"*|*"connection reset"*|*"connection refused"*|*"could not connect"*|*"network"*|*"temporarily unavailable"*|*"service unavailable"*|*"internal server error"*|*"bad gateway"*|*"gateway timeout"*|*" 500"*|*" 502"*|*" 503"*|*" 504"*|*"try again"*|*"broken pipe"*|*"error 109"*|*"communication with the server"*|*"cannot connect"*)
      return 0
      ;;
  esac
  return 1
}

altool_max_attempts="${SONAR_ALTOOL_MAX_ATTEMPTS:-4}"
altool_delay="${SONAR_ALTOOL_RETRY_DELAY:-15}"
if ! [[ "${altool_max_attempts}" =~ ^[0-9]+$ ]] || [[ "${altool_max_attempts}" -lt 1 ]]; then
  altool_max_attempts=4
fi
if ! [[ "${altool_delay}" =~ ^[0-9]+$ ]]; then
  altool_delay=15
fi

altool_attempt=1
while true; do
  altool_out=""
  altool_status=0
  set +e
  altool_out="$(xcrun altool --upload-app -t ios -f "${ipa}" \
    --api-key "${SONAR_APPSTORE_CONNECT_KEY_ID}" \
    --api-issuer "${SONAR_APPSTORE_CONNECT_ISSUER_ID}" \
    --p8-file-path "${api_key_path}" 2>&1)"
  altool_status=$?
  set -e
  if [[ "${altool_status}" -eq 0 ]]; then
    [[ -z "${altool_out}" ]] || printf '%s\n' "${altool_out}"
    break
  fi
  if [[ "${altool_attempt}" -ge "${altool_max_attempts}" ]] || ! altool_output_is_transient "${altool_out}"; then
    [[ -z "${altool_out}" ]] || printf '%s\n' "${altool_out}" >&2
    exit "${altool_status}"
  fi
  printf 'altool upload failed transiently (attempt %d/%d): %s\n' "${altool_attempt}" "${altool_max_attempts}" "${altool_out}" >&2
  if [[ "${altool_delay}" -gt 0 ]]; then
    sleep "${altool_delay}"
    altool_delay=$((altool_delay * 2))
    if [[ "${altool_delay}" -gt 60 ]]; then
      altool_delay=60
    fi
  fi
  altool_attempt=$((altool_attempt + 1))
done

#!/usr/bin/env bash
set -euo pipefail

project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
app_version="${AERODESK_VERSION:-0.1.0}"
if [[ "${GITHUB_REF_TYPE:-}" == "tag" ]]; then
  if [[ ! "${GITHUB_REF_NAME:-}" =~ ^v([0-9]+\.[0-9]+\.[0-9]+)$ ]]; then
    echo "Release tag must use vMAJOR.MINOR.PATCH: ${GITHUB_REF_NAME:-unknown}" >&2
    exit 1
  fi
  app_version="${BASH_REMATCH[1]}"
fi
if [[ ! "$app_version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]]; then
  echo "AERODESK_VERSION must use MAJOR.MINOR.PATCH: $app_version" >&2
  exit 1
fi
if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "AeroDesk.app requires macOS 14+ and Xcode command line tools." >&2
  exit 1
fi
if ! command -v swift >/dev/null || ! command -v go >/dev/null || ! command -v xcrun >/dev/null; then
  echo "Install Xcode command line tools (Swift 5.9+) and Go, then retry." >&2
  exit 1
fi

macos_sdk="${AERODESK_MACOS_SDK:-}"
if [[ -z "$macos_sdk" ]]; then
  # CLT 27.2 on the Mac used for validation lacks the SwiftUIMacros plugin,
  # while the installed 26.5 SDK builds this package successfully. Prefer the
  # tested SDK when it is installed, but allow newer Xcode installations to
  # select their current SDK when no tested SDK is available.
  tested_sdk_name="${AERODESK_MACOS_TESTED_SDK_NAME:-MacOSX26.5.sdk}"
  while IFS= read -r candidate; do
    if [[ -d "$candidate" ]]; then
      macos_sdk="$candidate"
      break
    fi
  done < <(find \
    /Library/Developer/CommandLineTools/SDKs \
    /Applications \
    -type d -name "$tested_sdk_name" -print 2>/dev/null)
fi
if [[ -z "$macos_sdk" ]]; then
  macos_sdk="$(xcrun --sdk macosx --show-sdk-path)"
fi
if [[ ! -d "$macos_sdk" ]]; then
  echo "macOS SDK not found: $macos_sdk" >&2
  echo "Set AERODESK_MACOS_SDK to an installed SDK path and retry." >&2
  exit 1
fi
export SDKROOT="$macos_sdk"
echo "Using macOS SDK: $macos_sdk"

app_path="$project_root/dist/AeroDesk.app"
mkdir -p "$app_path/Contents/MacOS" "$app_path/Contents/Helpers" "$app_path/Contents/Resources"

# Build explicitly for the requested Apple Silicon hosts, also on Intel Macs
# equipped with a recent Xcode SDK. Requires macOS 14+ at runtime.
(
  cd "$project_root"
  CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags='-s -w' \
    -o "$app_path/Contents/Helpers/aerodesk-engine" ./cmd/aerodesk-engine
)
swift build --sdk "$macos_sdk" --package-path "$project_root/macos" --configuration release --arch arm64
swift_bin_path="$(swift build --sdk "$macos_sdk" --package-path "$project_root/macos" --configuration release --arch arm64 --show-bin-path)"
cp "$swift_bin_path/AeroDesk" "$app_path/Contents/MacOS/AeroDesk"
cp "$project_root/macos/Resources/Info.plist" "$app_path/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Set :CFBundleShortVersionString $app_version" "$app_path/Contents/Info.plist"
/usr/libexec/PlistBuddy -c "Set :CFBundleVersion $app_version" "$app_path/Contents/Info.plist"
cp "$project_root/THIRD_PARTY_NOTICES.md" "$app_path/Contents/Resources/THIRD_PARTY_NOTICES.md"

signing_identity="${CODESIGN_IDENTITY:--}"
if [[ "$signing_identity" == "-" ]]; then
  codesign --force --sign - "$app_path/Contents/Helpers/aerodesk-engine"
  codesign --force --sign - "$app_path"
else
  codesign --force --options runtime --timestamp --sign "$signing_identity" \
    "$app_path/Contents/Helpers/aerodesk-engine"
  codesign --force --options runtime --timestamp --sign "$signing_identity" "$app_path"
fi
codesign --verify --deep --strict "$app_path"
echo "Built $app_path"
echo "Open this app bundle to grant Screen Recording and Accessibility permissions."
echo "Ad-hoc builds are for local testing. Distribution requires Developer ID signing and notarization."

#!/usr/bin/env bash
set -euo pipefail

if [[ $# -ne 1 ]]; then
  echo "Usage: $0 path/to/AeroDesk-macos-arm64.dmg" >&2
  exit 2
fi
if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "DMG smoke checks require macOS." >&2
  exit 1
fi

dmg_path="$(cd "$(dirname "$1")" && pwd)/$(basename "$1")"
mount_root="$(mktemp -d)"
test_home="$(mktemp -d)"
mounted=0
cleanup() {
  if [[ "$mounted" == 1 ]]; then
    hdiutil detach -quiet "$mount_root" || true
  fi
  if [[ -n "${test_keychain:-}" && -e "$test_keychain" ]]; then
    security delete-keychain "$test_keychain" || true
  fi
  rm -rf "$mount_root" "$test_home"
}
trap cleanup EXIT

hdiutil attach -quiet -readonly -nobrowse -mountpoint "$mount_root" "$dmg_path"
mounted=1
bundle="$mount_root/AeroDesk.app"
[[ -d "$bundle" ]]
[[ -L "$mount_root/Applications" ]]
plutil -lint "$bundle/Contents/Info.plist"
[[ "$(/usr/libexec/PlistBuddy -c 'Print :CFBundleIdentifier' "$bundle/Contents/Info.plist")" == "io.aerodesk.host" ]]
codesign --verify --deep --strict "$bundle"
for required in \
  "$bundle/Contents/MacOS/AeroDesk" \
  "$bundle/Contents/Helpers/aerodesk-engine" \
  "$bundle/Contents/Resources/THIRD_PARTY_NOTICES.md"; do
  [[ -f "$required" ]]
done
[[ -x "$bundle/Contents/MacOS/AeroDesk" ]]
[[ -x "$bundle/Contents/Helpers/aerodesk-engine" ]]
[[ "$(lipo -archs "$bundle/Contents/MacOS/AeroDesk")" == "arm64" ]]
[[ "$(lipo -archs "$bundle/Contents/Helpers/aerodesk-engine")" == "arm64" ]]

# Copying the app bundle models install and replacement. User data lives outside
# the bundle, so replacing or removing the app must leave it untouched.
applications="$test_home/Applications"
support="$test_home/Library/Application Support/AeroDesk"
installed_app="$applications/AeroDesk.app"
test_keychain="$test_home/AeroDesk-Installer-Smoke.keychain-db"
test_keychain_password="aerodesk-installer-smoke"
identity_secret="0123456789abcdef0123456789abcdef"
mkdir -p "$applications" "$support"
printf '%s\n' '{"version":1,"devices":[]}' > "$support/paired-devices-v1.json"
security create-keychain -p "$test_keychain_password" "$test_keychain"
security unlock-keychain -p "$test_keychain_password" "$test_keychain"
security add-generic-password -U \
  -s "io.aerodesk.client-device-identity" \
  -a "ed25519.v1" \
  -w "$identity_secret" \
  "$test_keychain"
assert_identity_preserved() {
  local stored_secret
  stored_secret="$(security find-generic-password \
    -s "io.aerodesk.client-device-identity" \
    -a "ed25519.v1" \
    -w \
    "$test_keychain")"
  [[ "$stored_secret" == "$identity_secret" ]]
}

ditto "$bundle" "$installed_app"
[[ -x "$installed_app/Contents/MacOS/AeroDesk" ]]
[[ -x "$installed_app/Contents/Helpers/aerodesk-engine" ]]
assert_identity_preserved

rm -rf "$installed_app"
ditto "$bundle" "$installed_app"
[[ -f "$support/paired-devices-v1.json" ]]
assert_identity_preserved
rm -rf "$installed_app"
[[ ! -e "$installed_app" ]]
[[ -f "$support/paired-devices-v1.json" ]]
assert_identity_preserved
echo "DMG install, replacement, required files, app-data, and Keychain identity preservation passed."

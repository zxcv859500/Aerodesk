#!/usr/bin/env bash
set -euo pipefail

project_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
app_path="$project_root/dist/AeroDesk.app"
output_path="$project_root/dist/AeroDesk-macos-arm64.dmg"
stage_root="$(mktemp -d)"
trap 'rm -rf "$stage_root"' EXIT

if [[ "$(uname -s)" != "Darwin" ]]; then
  echo "AeroDesk DMG packaging requires macOS." >&2
  exit 1
fi
if [[ ! -d "$app_path" ]]; then
  echo "Build dist/AeroDesk.app before packaging." >&2
  exit 1
fi

mkdir -p "$stage_root/AeroDesk"
ditto "$app_path" "$stage_root/AeroDesk/AeroDesk.app"
ln -s /Applications "$stage_root/AeroDesk/Applications"
codesign --verify --deep --strict "$stage_root/AeroDesk/AeroDesk.app"
hdiutil create -quiet -volname "AeroDesk" -srcfolder "$stage_root/AeroDesk" \
  -format UDZO -ov "$output_path"
echo "Created $output_path"

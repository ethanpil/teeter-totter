#!/bin/bash
# Makes the two files that need the Wails command line program, on any system:
#   rsrc_windows_amd64.syso          icon, manifest and version, linked in by "go build"
#   MicrosoftEdgeWebview2Setup.exe   Microsoft's small installer, put inside ours
#
#   VERSION=0.1.0-beta.1 build/windows/resources.sh <folder>
set -euo pipefail
cd "$(dirname "$0")/../.."
. build/version.sh
out=$1; mkdir -p "$out"
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
sed "s/@VERSION@/$VERSION/; s/@VERSION4@/$VERSION4/g" build/windows/info.json > "$tmp/info.json"
wails3 generate syso -arch amd64 -icon assets/icon.ico -manifest build/windows/app.manifest \
  -info "$tmp/info.json" -out "$out/rsrc_windows_amd64.syso"
wails3 generate webview2bootstrapper -dir "$out"

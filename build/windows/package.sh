#!/bin/bash
# Builds the program, the installer and the no-install zip, in Git Bash on
# Windows or on Linux with mingw:
#   VERSION=0.1.0-beta.1 STAGE=<folder> RES=<folder> OUT=<folder> build/windows/package.sh
# Needed first: frontend/dist, STAGE from build/stage.sh windows_amd64, and RES
# from build/windows/resources.sh. Folders are relative to the repository.
set -euo pipefail
cd "$(dirname "$0")/../.."
. build/version.sh
: "${STAGE:?}" "${RES:?}" "${OUT:?}"
mkdir -p "$OUT"
full() { if command -v cygpath >/dev/null; then cygpath -aw "$1"; else realpath -m "$1"; fi; }
stage=$(full "$STAGE")
tmp=$(mktemp -d) syso=$PWD/rsrc_windows_amd64.syso; trap 'rm -rf "$tmp" "$syso"' EXIT

cp "$RES/rsrc_windows_amd64.syso" "$syso" # "go build" only looks beside main.go
GOOS=windows GOARCH=amd64 CGO_ENABLED=1 go build -tags production -trimpath -buildvcs=false \
  -ldflags "-s -w -H windowsgui -X main.version=$VERSION -extldflags=-static" -o "$STAGE/teeter-totter.exe" .
if objdump -p "$STAGE/teeter-totter.exe" | grep -iE "DLL Name: (libwinpthread|libgcc|libstdc)"; then
  echo "the program needs a file of the compiler that is not shipped" >&2; exit 1
fi

name=Teeter-Totter-$VERSION-windows-x64
MSYS2_ARG_CONV_EXCL='*' "${MAKENSIS:-makensis}" -V2 -WX "-DVERSION=$VERSION" "-DVERSION4=$VERSION4" "-DSTAGE=$stage" \
  "-DICON=$(full assets/icon.ico)" "-DOUTFILE=$(full "$OUT/$name-setup.exe")" \
  "-DWEBVIEW2=$(full "$RES/MicrosoftEdgeWebview2Setup.exe")" build/windows/installer.nsi

# The zip has the same files, and the mark that keeps the data beside the program.
mkdir "$tmp/Teeter Totter"
cp -R "$STAGE/." "$tmp/Teeter Totter/"
echo "Because of this file, Teeter Totter keeps its data in the folder \"data\" beside it." > "$tmp/Teeter Totter/portable.txt"
zip=$(full "$OUT/$name-portable.zip"); rm -f "$zip"
cd "$tmp"
if command -v 7z >/dev/null; then 7z a -tzip -mx=9 -bso0 "$zip" "Teeter Totter"; else zip -q9r "$zip" "Teeter Totter"; fi

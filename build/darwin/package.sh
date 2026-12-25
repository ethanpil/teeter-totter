#!/bin/bash
# Builds "Teeter Totter.app" and the dmg, on a Mac:
#   VERSION=0.1.0-beta.1 ARCH=arm64|amd64 STAGE=<folder> OUT=<folder> build/darwin/package.sh
# Needed first: frontend/dist, and STAGE from build/stage.sh darwin_$ARCH. The
# program is started once at the end, so ARCH must run on this Mac.
set -euo pipefail
cd "$(dirname "$0")/../.."
. build/version.sh
: "${ARCH:?}" "${STAGE:?}" "${OUT:?}"
export MACOSX_DEPLOYMENT_TARGET=12.0 CGO_ENABLED=1 GOOS=darwin GOARCH=$ARCH
export CGO_CFLAGS="-O2 -mmacosx-version-min=12.0" CGO_LDFLAGS="-mmacosx-version-min=12.0"
mkdir -p "$OUT"; tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
app="$tmp/dmg/Teeter Totter.app" c="$tmp/dmg/Teeter Totter.app/Contents"
mkdir -p "$c/MacOS" "$c/Resources" "$c/Frameworks"

go build -tags production -trimpath -buildvcs=false -ldflags "-s -w -X main.version=$VERSION" -o "$c/MacOS/teeter-totter" .
sed "s/@BASE@/$BASE/; s/@BUILD@/${BUILD:-1}/; s/@VERSION@/$VERSION/" build/darwin/Info.plist > "$c/Info.plist"
cp -R "$STAGE/." "$c/Resources/"
mv "$c/Resources/"*.dylib "$c/Frameworks/"
cp assets/icon.icns "$c/Resources/"
printf 'APPL????' > "$c/PkgInfo"
plutil -lint "$c/Info.plist"

# Macs with Apple silicon refuse unsigned programs. Libraries first, then the app.
xattr -cr "$app"
codesign --force --sign - "$c/Frameworks/"*.dylib
codesign --force --sign - "$app"
codesign --verify --deep --strict --verbose=2 "$app"
for f in "$c/MacOS/teeter-totter" "$c/Frameworks/"*.dylib; do
  min=$(vtool -show-build "$f" | awk '$1=="minos"||$1=="version"{print $2; exit}')
  case $min in 10.* | 11.* | 12.0) ;; *) echo "$f asks for macOS $min instead of 12.0" >&2; exit 1 ;; esac
done
"$c/MacOS/teeter-totter" -self-test

ln -s /Applications "$tmp/dmg/Applications"
cp build/darwin/window.DS_Store "$tmp/dmg/.DS_Store" # made by window.py
case $ARCH in arm64) chip=apple-silicon ;; *) chip=intel ;; esac
dmg="$OUT/Teeter-Totter-$VERSION-mac-$chip.dmg"; rm -f "$dmg"
for i in 1 2 3 4 5; do # hdiutil now and then says "Resource busy" on build servers
  hdiutil create -volname "Teeter Totter" -srcfolder "$tmp/dmg" -fs HFS+ -format UDZO -imagekey zlib-level=9 -ov "$dmg" && break
  [ "$i" -lt 5 ] || exit 1
  sleep 5
done
hdiutil verify "$dmg"

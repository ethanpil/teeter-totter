#!/bin/bash
# Copies the app from its dmg, starts it and closes it again:
#   build/darwin/try.sh <dmg>
set -euo pipefail
tmp=$(mktemp -d) disk=$tmp/disk
app="$tmp/Zoë 名前/Teeter Totter.app" # people have such names in their folders
mkdir "$disk" "$tmp/Zoë 名前"
hdiutil attach -nobrowse -readonly -mountpoint "$disk" "$1"
trap 'hdiutil detach "$disk" -force; rm -rf "$tmp"' EXIT
[[ $(readlink "$disk/Applications") = /Applications && -f $disk/.DS_Store ]] ||
  { echo "the window of the dmg is not complete" >&2; exit 1; }
ditto "$disk/Teeter Totter.app" "$app"
codesign --verify --deep --strict "$app"
"$app/Contents/MacOS/teeter-totter" -self-test

log="$HOME/Library/Application Support/Teeter Totter/log.txt"
fail() { echo "$1" >&2; tail -n 40 "$log" >&2; exit 1; }
pages() { if [ -f "$log" ]; then grep -c "page loaded" "$log" || true; else echo 0; fi; }

before=$(pages) # the log goes on where the last start ended
"$app/Contents/MacOS/teeter-totter" & pid=$!
SECONDS=0
until [ "$(pages)" -gt "$before" ]; do
  kill -0 "$pid" || fail "the app stopped by itself"
  ((SECONDS < 90)) || fail "the page did not appear"
  sleep 0.2
done
echo "The page was there after $SECONDS s"
sleep 5
kill -0 "$pid" || fail "the app stopped by itself"
kill "$pid"
wait "$pid" || fail "the app did not close cleanly"

#!/bin/bash
# Starts the app from its dmg and closes it again:
#   build/darwin/try.sh <dmg>
set -euo pipefail
disk=$(mktemp -d)
hdiutil attach -nobrowse -mountpoint "$disk" "$1"
trap 'hdiutil detach "$disk" -force' EXIT
log="$HOME/Library/Application Support/Teeter Totter/log.txt"
fail() { echo "$1" >&2; tail -n 40 "$log" >&2; exit 1; }

"$disk/Teeter Totter.app/Contents/MacOS/teeter-totter" & pid=$!
SECONDS=0
until grep -qs "page loaded" "$log"; do
  kill -0 "$pid" || fail "the app stopped by itself"
  ((SECONDS < 90)) || fail "the page did not appear"
  sleep 0.2
done
echo "The page was there after $SECONDS s"
sleep 5
kill -0 "$pid" || fail "the app stopped by itself"
kill "$pid"
wait "$pid" || fail "the app did not close cleanly"

#!/bin/bash
# Starts the app from its dmg and closes it again:
#   build/darwin/try.sh <dmg>
set -euo pipefail
disk=$(mktemp -d)
hdiutil attach -nobrowse -mountpoint "$disk" "$1"
trap 'hdiutil detach "$disk" -force' EXIT
"$disk/Teeter Totter.app/Contents/MacOS/teeter-totter" & pid=$!
sleep 15
kill -0 "$pid" || { echo "the app stopped by itself" >&2; exit 1; }
kill "$pid"
wait "$pid" || { echo "the app did not close cleanly" >&2; exit 1; }

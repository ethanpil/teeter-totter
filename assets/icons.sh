#!/usr/bin/env bash
# Builds the app icons from the two SVG files. Run by hand on Linux when the logo
# changes and commit the results, so that release machines need no SVG tool.
# Needs rsvg-convert (apt install librsvg2-bin) and python3.
set -euo pipefail
cd "$(dirname "$0")"
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

png() { # source size name
  rsvg-convert --width "$2" --height "$2" "$1" --output "$work/$3.png"
}

for size in 16 24 32 48; do png teeter-totter-icon-small.svg "$size" "win-$size"; done
for size in 64 128 256; do png teeter-totter-icon.svg "$size" "win-$size"; done

# macOS draws icons on an 824 of 1024 plate, so its versions get a clear margin.
for name in teeter-totter-icon teeter-totter-icon-small; do
  sed '0,/viewBox="0 0 512 512"/s//viewBox="-62 -62 636 636"/' "$name.svg" > "$work/$name.svg"
  grep -q 'viewBox="-62 ' "$work/$name.svg"
done
png "$work/teeter-totter-icon-small.svg" 32 mac-32
for size in 64 128 256 512 1024; do png "$work/teeter-totter-icon.svg" "$size" "mac-$size"; done

python3 -I - "$work" <<'PY'
import pathlib, struct, sys

work = pathlib.Path(sys.argv[1])
read = lambda name: (work / f"{name}.png").read_bytes()

# ICO: a directory, then the PNG files. 256 is written as 0.
images = [(s, read(f"win-{s}")) for s in (16, 24, 32, 48, 64, 128, 256)]
offset = 6 + 16 * len(images)
head = struct.pack("<HHH", 0, 1, len(images))
for size, data in images:
    head += struct.pack("<BBBBHHII", size % 256, size % 256, 0, 0, 1, 32, len(data), offset)
    offset += len(data)
pathlib.Path("icon.ico").write_bytes(head + b"".join(data for _, data in images))

# ICNS: typed chunks. The plain 16 and 32 pixel types are left out, because some
# macOS versions draw PNG data in them wrongly; ic11 and ic12 (their Retina
# twins) are scaled instead.
kinds = {"ic11": 32, "ic12": 64, "ic07": 128, "ic13": 256, "ic08": 256, "ic14": 512, "ic09": 512, "ic10": 1024}
body = b""
for kind, size in kinds.items():
    data = read(f"mac-{size}")
    body += kind.encode() + struct.pack(">I", len(data) + 8) + data
pathlib.Path("icon.icns").write_bytes(b"icns" + struct.pack(">I", len(body) + 8) + body)
PY
cp "$work/win-256.png" icon-256.png

# Inside the app the dark logo needs a thin edge to stand out on dark surfaces.
with_edge() { # source width target
  local edge="<rect x=\"$(($2 / 2))\" y=\"$(($2 / 2))\" width=\"$((512 - $2))\" height=\"$((512 - $2))\" rx=\"$((116 - $2 / 2))\" fill=\"none\" stroke=\"#5B668A\" stroke-width=\"$2\" />"
  sed "s|</svg>|  $edge\n</svg>|" "$1" > "$3"
}
with_edge teeter-totter-icon.svg 8 ../frontend/public/logo.svg
with_edge teeter-totter-icon-small.svg 20 ../frontend/public/logo-small.svg
echo "Wrote assets/icon.ico, icon.icns, icon-256.png and frontend/public/logo*.svg"

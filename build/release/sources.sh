#!/bin/bash
# Collects what the licences ask us to publish beside the packages:
#   VERSION=0.1.0-beta.1 build/release/sources.sh <folder>
# Needed first: scripts/native.sh. The source code is that of the last commit.
set -euo pipefail
cd "$(dirname "$0")/../.."
. build/version.sh
out=$1 name=Teeter-Totter-$VERSION; mkdir -p "$out"

git archive --format=tar.gz --prefix="$name/" -o "$out/$name-source.tar.gz" HEAD
git archive --format=zip --prefix="$name-licences/" -o "$out/$name-licences.zip" HEAD \
  LICENSE licences/NOTICE.md licences/go licences/native licences/web licences/data tools/mirror/notices/kitten

# Exactly the archives that the libraries in the packages were built from.
for part in espeak-ng lame; do
  files=("third_party/downloads/$part-"*.tar.gz)
  sum=$(sha256sum "${files[0]}" | cut -d ' ' -f 1)
  if [ ${#files[@]} != 1 ] || ! grep -q "_SHA=$sum" scripts/native.sh; then
    echo "third_party/downloads does not have the one $part archive of scripts/native.sh" >&2; exit 1
  fi
  cp "${files[0]}" "$out/"
done

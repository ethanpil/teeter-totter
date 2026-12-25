#!/bin/bash
# Collects everything that ships beside the program in one folder:
#   build/stage.sh windows_amd64 <folder>
# Needed first: scripts/native.sh <target>
set -euo pipefail
cd "$(dirname "$0")/.."
target=$1 stage=$2 native=third_party/$1
[ -d "$native/runtime" ] || { echo "run scripts/native.sh $target first" >&2; exit 1; }
if [[ $target = windows_* && ! -f $native/runtime/msvcp140.dll ]]; then
  echo "$native/runtime has no Visual C++ files: this build is only for tests (see docs/BUILDING.md)" >&2
  [ "${TEST_BUILD:-}" = 1 ] || exit 1
fi
go run ./build/starter
rm -rf "$stage"; mkdir -p "$stage/licences"
cp -R "$native/runtime/." third_party/espeak-ng-data third_party/models "$stage/"
if [ -d third_party/samples ]; then cp -R third_party/samples "$stage/"; fi
cp -R licences/NOTICE.md licences/go licences/native licences/web licences/data "$stage/licences/"
# The bundled model has a licence of its own.
mkdir "$stage/licences/models"
cp -R tools/mirror/notices/kitten "$stage/licences/models/"
cp LICENSE "$stage/LICENSE.txt"

#!/usr/bin/env bash
# Builds ONNX Runtime for Macs with an Intel processor:
#
#   scripts/native/onnxruntime-mac-intel.sh <work folder> <output folder>
#
# Microsoft no longer publishes this build. Other people's builds of 1.28 crash
# with "illegal instruction" when a compressed model runs on a processor that
# has AVX2 but not AVX-VNNI, which is every Intel Mac: ONNX Runtime compiles all
# its AVX2 code with -mavxvnni, and clang then uses those instructions wherever
# they fit. This build leaves the flag out. Later versions no longer need this
# (https://github.com/microsoft/onnxruntime/pull/28767), but the Go binding is
# made for 1.28.
#
# Runs in .github/workflows/native-mac-intel.yml, which publishes the result for
# scripts/native.sh. Needs Xcode, CMake 3.28 or later and Python 3.
set -euo pipefail

VERSION=1.28.3
COMMIT=0d68ff6b3b72b04aac578decd6c4c45d322bb962 # tag v1.28.3
MACOS=12.0 # the oldest macOS the app runs on

work=${1:?work folder}
mkdir -p "$work" "${2:?output folder}"
out=$(cd "$2" && pwd)
src=$work/onnxruntime

if [ ! -d "$src" ]; then
  git init -q "$src"
  git -C "$src" fetch -q --depth 1 https://github.com/microsoft/onnxruntime "$COMMIT"
  git -C "$src" checkout -q FETCH_HEAD
fi

flags=$src/cmake/onnxruntime_mlas.cmake
sed -i '' 's/"-mavx2 -mfma -mf16c -mavxvnni"/"-mavx2 -mfma -mf16c"/' "$flags"
if grep -q '^[^#]*COMPILE_FLAGS.*-mavxvnni' "$flags"; then
  echo "$flags still uses -mavxvnni" >&2
  exit 1
fi

python3 "$src/tools/ci_build/build.py" --build_dir "$work/build" --config Release --update --build \
  --build_shared_lib --skip_submodule_sync --skip_tests --parallel --compile_no_warning_as_error \
  --osx_arch x86_64 --cmake_extra_defines onnxruntime_BUILD_UNIT_TESTS=OFF CMAKE_OSX_DEPLOYMENT_TARGET=$MACOS

lib=$out/libonnxruntime-$VERSION-darwin_amd64.dylib
cp "$work/build/Release/libonnxruntime.$VERSION.dylib" "$lib"
install_name_tool -id @rpath/libonnxruntime.dylib "$lib"

if [[ $(otool -l "$lib") != *"minos $MACOS"$'\n'* ]]; then
  echo "$lib is not made for macOS $MACOS" >&2
  exit 1
fi

# The kernel for AVX2 without AVX-VNNI must not use VNNI instructions.
bad=$(objdump -d --no-show-raw-insn "$lib" | awk '/>:$/ { avx2 = /_avx2/ && !/vnni/ } avx2 && /vpdp/' | head -n 3)
if [ -n "$bad" ]; then
  printf 'AVX-VNNI instructions in AVX2 code:\n%s\n' "$bad" >&2
  exit 1
fi
strip -x "$lib"
codesign --force --sign - "$lib"
(cd "$out" && shasum -a 256 "$(basename "$lib")" | tee "$(basename "$lib").sha256")

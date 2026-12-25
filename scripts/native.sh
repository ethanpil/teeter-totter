#!/usr/bin/env bash
# Fetches and builds the native parts of Teeter Totter:
#
#   scripts/native.sh [windows_amd64 | darwin_arm64 | darwin_amd64 | linux_amd64]
#
# Without an argument it builds for this computer. The result:
#
#   third_party/<target>/lib       static libraries: espeak-ng, LAME, dr_mp3
#   third_party/<target>/include   their headers
#   third_party/<target>/runtime   shared libraries to ship with the app
#   third_party/espeak-ng-data     pronunciation data, the same for every target
#
# Needs bash, curl, tar, a C compiler and ar; unzip to cross-build for Windows.
# Every download is pinned by sha256. Finished parts are skipped, so running it
# again is cheap. CC, AR, HOSTCC and HOSTAR override the tools. See
# docs/BUILDING.md.
#
# Must work with bash 3.2 (macOS) and Git Bash. All paths are relative to the
# repository, because Git Bash and gcc.exe disagree about absolute ones.
set -euo pipefail
cd "$(dirname "$0")/.."
export LC_ALL=C

ESPEAK_COMMIT=724808c5a83f9ef95fdd0db886ba7ba537ff224a # has espeak_TextToPhonemesWithTerminator; release 1.52.0 does not
ESPEAK_SHA=7d8ebd78201923a443245362a928999977d1721c3eeba596eafc6ea8db7e243c
ESPEAK_DATA_SHA=4fde14131b6fe8b98fab1b95f584ca557ac8d628d3c0888f5bd19858beda85c5 # tree_sha of the finished data
LAME_VERSION=3.100
LAME_SHA=ddfe36cab873794038ae2c1210557ad34857a4b6bdc515785d1da9e175b1da1e
DRMP3_COMMIT=aec2dd20667f54acfdb66031217df6d240f56c52 # release 0.7.4
DRMP3_SHA=f5c8020eeebb79877184432efdd2651f24869f5bb8f379d45450fd0aed1ee915
ORT_VERSION=1.28.3
ORT_MAC_TAG=v2.0.4 # sherpa-onnx-go-macos, for Apple silicon; holds ONNX Runtime 1.28.2

TP=third_party
DOWNLOADS=$TP/downloads
ESPEAK_SRC=$TP/src/espeak-ng-$ESPEAK_COMMIT
LAME_SRC=$TP/src/lame-$LAME_VERSION
DRMP3_FILE=dr_mp3-$DRMP3_COMMIT.h
DATA=$TP/espeak-ng-data

say() { echo "native: $*"; }
die() {
  echo "native: $*" >&2
  exit 1
}

sha256() {
  if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi
}
sha_of() { sha256 "$1" | cut -d ' ' -f 1; }

# has_sha <file> <sha256>
has_sha() { [ -f "$1" ] && [ "$(sha_of "$1")" = "$2" ]; }

# tree_sha <dir>: one hash over the names and contents of all files. Git Bash
# marks binary mode with "*", hence the cut.
tree_sha() {
  (cd "$1" && find . -type f | sort | while IFS= read -r f; do echo "$(sha_of "$f") $f"; done) | sha256 | cut -d ' ' -f 1
}

# fetch <file name> <sha256> <url>...: tries each address in turn
fetch() {
  local out=$DOWNLOADS/$1 sha=$2 url
  shift 2
  has_sha "$out" "$sha" && return
  mkdir -p "$DOWNLOADS"
  for url in "$@"; do
    say "downloading $url"
    if curl -fsSL --retry 3 --connect-timeout 30 -o "$out.part" "$url"; then
      if has_sha "$out.part" "$sha"; then
        mv "$out.part" "$out"
        return
      fi
      say "wrong sha256 $(sha_of "$out.part"), expected $sha"
    fi
    rm -f "$out.part"
  done
  die "could not download $(basename "$out")"
}

# unpack <archive name> <finished dir> [tar option...]
unpack() {
  local archive=$DOWNLOADS/$1 dir=$2 tmp=$TP/src/unpacking
  shift 2
  [ -d "$dir" ] && return
  rm -rf "${tmp:?}"
  mkdir -p "$tmp"
  tar -xzf "$archive" -C "$tmp" "$@"
  mv "$tmp/$(basename "$dir")" "$dir"
  rm -rf "${tmp:?}"
}

get_sources() {
  fetch "espeak-ng-$ESPEAK_COMMIT.tar.gz" $ESPEAK_SHA \
    "https://github.com/espeak-ng/espeak-ng/archive/$ESPEAK_COMMIT.tar.gz"
  fetch "lame-$LAME_VERSION.tar.gz" $LAME_SHA \
    "https://downloads.sourceforge.net/project/lame/lame/$LAME_VERSION/lame-$LAME_VERSION.tar.gz" \
    "https://deb.debian.org/debian/pool/main/l/lame/lame_$LAME_VERSION.orig.tar.gz"
  fetch "$DRMP3_FILE" $DRMP3_SHA \
    "https://raw.githubusercontent.com/mackron/dr_libs/$DRMP3_COMMIT/dr_mp3.h"
  # src/include/espeak is a symbolic link, which Windows may refuse to create
  unpack "espeak-ng-$ESPEAK_COMMIT.tar.gz" "$ESPEAK_SRC" --exclude='*/src/include/espeak'
  unpack "lame-$LAME_VERSION.tar.gz" "$LAME_SRC"
}

# ---------- static libraries ----------

ESPEAK_FLAGS=(-O2 -fPIC -fwrapv -fno-exceptions -fvisibility=hidden -w
  -D_FILE_OFFSET_BITS=64 -DN_PATH_HOME=4096 -DLIBESPEAK_NG_EXPORT=1
  '-DPATH_ESPEAK_DATA="/nonexistent/espeak-ng-data"'
  "-I$ESPEAK_SRC/src/include" "-I$ESPEAK_SRC/src/include/compat" "-I$ESPEAK_SRC/src/ucd-tools/src/include"
  "-I$ESPEAK_SRC/src/libespeak-ng" -Iscripts/native -include win_utf8.h)

# build_espeak <os> <object dir> <library>; uses $cc and $ar
build_espeak() {
  local os=$1 obj=$2 lib=$3 mkstemp=1 f
  [ "$os" = windows ] && mkstemp=0
  mkdir -p "$obj" "$(dirname "$lib")"
  cat >"$obj/config.h" <<C
#define HAVE_MKSTEMP $mkstemp
#define HAVE_NBTOOL_CONFIG_H 0
#define HAVE_DECL_OPTRESET 0
#define HAVE_SYS_ENDIAN_H 0
#define HAVE_ISWBLANK 1
#define USE_ASYNC 0
#define USE_KLATT 0
#define USE_LIBPCAUDIO 0
#define USE_LIBSONIC 0
#define USE_MBROLA 0
#define USE_SPEECHPLAYER 0
#define PACKAGE_VERSION "1.52.0.1"
C
  for f in common mnemonics error ieee80 compiledata compiledict dictionary encoding intonation langopts \
    numbers phoneme phonemelist readclause setlengths soundicon spect ssml synthdata synthesize tr_languages \
    translate translateword voices wavegen speech espeak_api; do
    $cc "${ESPEAK_FLAGS[@]}" "-I$obj" -c "$ESPEAK_SRC/src/libespeak-ng/$f.c" -o "$obj/$f.o"
  done
  for f in case categories ctype proplist scripts tostring; do
    $cc "${ESPEAK_FLAGS[@]}" "-I$obj" -c "$ESPEAK_SRC/src/ucd-tools/src/$f.c" -o "$obj/ucd_$f.o"
  done
  $cc -O2 -fPIC -Iscripts/native -c scripts/native/win_utf8.c -o "$obj/win_utf8.o"
  rm -f "$lib"
  $ar rcs "$lib" "$obj"/*.o
}

# build_lame <arch> <object dir> <library>: the encoder only, without nasm or the
# decoder; uses $cc and $ar
build_lame() {
  local arch=$1 obj=$2 lib=$3 f
  local flags=(-O3 -fPIC -fvisibility=hidden -w -DHAVE_CONFIG_H -DNDEBUG
    "-I$obj" "-I$LAME_SRC/include" "-I$LAME_SRC/libmp3lame" "-I$LAME_SRC/mpglib")
  mkdir -p "$obj" "$(dirname "$lib")"
  cat >"$obj/config.h" <<C
#include <stdint.h>
#define STDC_HEADERS 1
#define HAVE_ERRNO_H 1
#define HAVE_FCNTL_H 1
#define HAVE_LIMITS_H 1
#define HAVE_INTTYPES_H 1
#define HAVE_STDINT_H 1
#define HAVE_STRCHR 1
#define HAVE_MEMCPY 1
#define PACKAGE "lame"
#define VERSION "$LAME_VERSION"
#define PROTOTYPES 1
#define USE_FAST_LOG 1
#define LAME_LIBRARY_BUILD 1
typedef long double ieee854_float80_t;
typedef double ieee754_float64_t;
typedef float ieee754_float32_t;
C
  if [ "$arch" = amd64 ]; then
    echo '#define HAVE_XMMINTRIN_H 1' >>"$obj/config.h"
    $cc "${flags[@]}" -c "$LAME_SRC/libmp3lame/vector/xmm_quantize_sub.c" -o "$obj/xmm_quantize_sub.o"
  fi
  for f in VbrTag bitstream encoder fft gain_analysis id3tag lame newmdct presets psymodel quantize \
    quantize_pvt reservoir set_get tables takehiro util vbrquantize version mpglib_interface; do
    $cc "${flags[@]}" -c "$LAME_SRC/libmp3lame/$f.c" -o "$obj/$f.o"
  done
  rm -f "$lib"
  $ar rcs "$lib" "$obj"/*.o
}

# build_drmp3 <include dir> <object dir> <library>; uses $cc and $ar
build_drmp3() {
  mkdir -p "$1" "$2" "$(dirname "$3")"
  cp "$DOWNLOADS/$DRMP3_FILE" "$1/dr_mp3.h"
  $cc -O2 -fPIC -fvisibility=hidden -w "-I$1" -c scripts/native/dr_mp3.c -o "$2/dr_mp3.o"
  rm -f "$3"
  $ar rcs "$3" "$2/dr_mp3.o"
}

# The libraries are rebuilt when this script, its C files or the compiler change.
libs_stamp() {
  {
    cat scripts/native.sh scripts/native/*
    echo "$cc"
    $cc --version
  } | sha256 | cut -d ' ' -f 1
}

build_libs() {
  local out=$TP/$target build=$TP/build/$target stamp
  stamp=$(libs_stamp)
  if [ "$(cat "$out/libs.stamp" 2>/dev/null)" = "$stamp" ]; then
    say "libraries for $target are up to date"
    return
  fi
  if [ -d "$out/lib" ]; then
    say "note: Go does not notice a changed library; run 'go clean -cache' if you link the new one here"
  fi
  say "building libraries for $target with: $cc"
  get_sources
  rm -rf "${build:?}"
  build_espeak "$os" "$build/espeak" "$build/lib/libespeak-ng.a"
  build_lame "$arch" "$build/lame" "$build/lib/libmp3lame.a"
  build_drmp3 "$build/include" "$build/dr_mp3" "$build/lib/libdr_mp3.a"
  mkdir -p "$out" "$build/include/espeak-ng" "$build/include/lame"
  cp "$ESPEAK_SRC"/src/include/espeak-ng/*.h "$build/include/espeak-ng/"
  cp "$LAME_SRC/include/lame.h" "$build/include/lame/"
  rm -rf "${out:?}/libs.stamp" "${out:?}/lib" "${out:?}/include"
  mv "$build/lib" "$build/include" "$out/"
  rm -rf "${build:?}"
  echo "$stamp" >"$out/libs.stamp"
}

# ---------- espeak-ng-data ----------

# The language list of espeak-ng's cmake/data.cmake.
DICTIONARIES="ab af am an ar as az ba be bg bn bpy bs ca chr cmn crh cs cv cy da de el en eo es et eu fa
  fi fr ga gd gn grc gu hak haw he hi hr ht hu hy ia id io is it ja jbo ka kk kl kn kok ko ku ky la lb lfn
  lt lv mi mk ml mn mr ms mto mt my nci ne nl nog no om or pap pa piqd pl pt py qdb quc qu qya ro ru rup sd
  shn si sjn sk sl smj sq sr sv sw ta te ti th tk tn tr tt ug uk ur uz vi yue"

# The data is made by espeak-ng itself, so this needs a compiler for this computer.
build_data() {
  if [ -d $DATA ] && [ "$(tree_sha $DATA)" = $ESPEAK_DATA_SHA ]; then
    say "espeak-ng-data is up to date"
    return
  fi
  local cc ar=${HOSTAR:-ar} work=$TP/build/data static='' lang got
  cc=${HOSTCC:-$(default_cc "$host")}
  say "building espeak-ng-data"
  get_sources
  rm -rf "${work:?}"
  build_espeak "$host_os" "$work/obj" "$work/libespeak-ng.a"
  [ "$host_os" = windows ] && static=-static
  $cc "${ESPEAK_FLAGS[@]}" "-I$work/obj" "$ESPEAK_SRC/src/espeak-ng.c" -o "$work/espeak-ng" "$work/libespeak-ng.a" -lm $static

  mkdir -p "$work/espeak-ng-data/voices"
  cp -R "$ESPEAK_SRC/espeak-ng-data/lang" "$work/espeak-ng-data/"
  cp -R "$ESPEAK_SRC/espeak-ng-data/voices/!v" "$work/espeak-ng-data/voices/"
  cp -R "$ESPEAK_SRC/phsource" "$ESPEAK_SRC/dictsource" "$work/"
  # Same correction as piper1-gpl: these lines only repeat the ASCII phoneme name.
  grep -vE '^  ipa (tS|dZ|S|N|X)$' "$ESPEAK_SRC/phsource/ph_kyrgyz" >"$work/phsource/ph_kyrgyz"
  cp "$work"/dictsource/extra/*_listx "$work/dictsource/" # extended dictionaries for cmn, ru, yue

  (
    export ESPEAK_DATA_PATH=..
    cd "$work/phsource"
    ../espeak-ng --compile-intonations && ../espeak-ng --compile-phonemes || exit 1
    cd ../dictsource
    for lang in $DICTIONARIES; do
      ../espeak-ng "--compile=$lang" || exit 1
    done
  ) >"$work/log" 2>&1 || {
    tail -n 30 "$work/log" >&2
    die "could not compile espeak-ng-data"
  }

  # A list for developers that nothing reads. Its line ends differ on Windows.
  rm "$work/espeak-ng-data/phondata-manifest"
  got=$(tree_sha "$work/espeak-ng-data")
  [ "$got" = $ESPEAK_DATA_SHA ] || die "espeak-ng-data differs from the tested version: $got"
  rm -rf "${DATA:?}"
  mv "$work/espeak-ng-data" $DATA
  rm -rf "${work:?}"
}

# ---------- shared libraries that ship with the app ----------

# install_file <from> <to> <sha256>
install_file() {
  has_sha "$1" "$3" || die "$1 is not the expected file"
  cp "$1" "$2.part"
  mv "$2.part" "$2"
}

# unzip_one <archive> <file inside> <folder>. Git Bash has no unzip, but Windows
# itself has a tar that reads zip files.
unzip_one() {
  if command -v unzip >/dev/null; then
    unzip -qj "$1" "$2" -d "$3"
  else
    "$(cygpath "$SYSTEMROOT")/System32/tar.exe" -xf "$1" -C "$3" --strip-components=2 "$2"
  fi
}

# ort_from_microsoft <archive> <sha256> <file inside> <name to ship> <sha256>
ort_from_microsoft() {
  local dst=$TP/$target/runtime/$4 tmp=$TP/build/ort inside=${1%.*}/lib/$3
  has_sha "$dst" "$5" && return
  fetch "$1" "$2" "https://github.com/microsoft/onnxruntime/releases/download/v$ORT_VERSION/$1"
  rm -rf "${tmp:?}"
  mkdir -p "$tmp"
  case $1 in
    *.zip) unzip_one "$DOWNLOADS/$1" "$inside" "$tmp" ;;
    *) tar -xzf "$DOWNLOADS/$1" -C "$tmp" --strip-components=2 "$inside" ;;
  esac
  install_file "$tmp/$3" "$dst" "$5"
  rm -rf "${tmp:?}"
}

# ort_for_mac <file name> <sha256> <url>
ort_for_mac() {
  local dst=$TP/$target/runtime/libonnxruntime.dylib
  has_sha "$dst" "$2" && return
  fetch "$1" "$2" "$3"
  install_file "$DOWNLOADS/$1" "$dst" "$2"
}

# onnxruntime.dll needs Microsoft's C++ runtime, which Windows does not include.
# Visual Studio has a copy that may be shipped. Versions before 14.40 are too old
# for this build of ONNX Runtime.
copy_vc_runtime() {
  local out=$TP/$target/runtime dir newest='' f
  for dir in /c/Program\ Files*/Microsoft\ Visual\ Studio/*/*/VC/Redist/MSVC/14.[4-9]*/x64/Microsoft.VC14*.CRT; do
    [ -d "$dir" ] && newest=$dir
  done
  if [ -z "$newest" ]; then
    say "no Visual Studio here: before packaging, put msvcp140.dll, msvcp140_1.dll, vcruntime140.dll and vcruntime140_1.dll (14.40 or later) into $out"
    return
  fi
  say "Visual C++ runtime from $newest"
  for f in msvcp140 msvcp140_1 vcruntime140 vcruntime140_1; do cp "$newest/$f.dll" "$out/"; done
}

get_runtime() {
  mkdir -p "$TP/$target/runtime" "$TP/build"
  case $target in
    windows_amd64)
      ort_from_microsoft onnxruntime-win-x64-$ORT_VERSION.zip \
        1d6fab48e85f948436af7c8c971d2c145cf224e2c444755dec894f8b0de11a83 onnxruntime.dll onnxruntime.dll \
        4d2774a5f64e4a230b16b74b167171e92f65b0683c19680c1d04fb284b92a6e2
      copy_vc_runtime
      ;;
    linux_amd64)
      ort_from_microsoft onnxruntime-linux-x64-$ORT_VERSION.tgz \
        db14e4863bd37893fc59729d986ab2a0d043d10b7d44da1913c4982b7e3d009c libonnxruntime.so.$ORT_VERSION libonnxruntime.so \
        5a1ce74e56e8c4b278d5a9e9d12b7192d9f70811084dde9616da4fa1710efc5a
      ;;
    darwin_arm64)
      ort_for_mac "libonnxruntime-$ORT_MAC_TAG-darwin_arm64.dylib" b0613d0ae53199a83b05fa48e169211498e9d40d54beaa372068ebe5ec5b0929 \
        "https://raw.githubusercontent.com/k2-fsa/sherpa-onnx-go-macos/$ORT_MAC_TAG/lib/aarch64-apple-darwin/libonnxruntime.dylib"
      ;;
    darwin_amd64)
      # our own build, see scripts/native/onnxruntime-mac-intel.sh
      ort_for_mac "libonnxruntime-$ORT_VERSION-darwin_amd64.dylib" 3e17b67170d463af6aba3d2d6a985017cc86ebe014416789ac3b0f1ca6918fce \
        "https://github.com/ethanpil/teeter-totter/releases/download/native-2/libonnxruntime-$ORT_VERSION-darwin_amd64.dylib"
      ;;
  esac
}

# ---------- main ----------

host_target() {
  local os arch
  case $(uname -s) in
    Linux) os=linux ;;
    Darwin) os=darwin ;;
    MINGW* | MSYS* | CYGWIN*) os=windows ;;
    *) die "unknown system $(uname -s)" ;;
  esac
  case $(uname -m) in
    x86_64) arch=amd64 ;;
    arm64 | aarch64) arch=arm64 ;;
    *) die "unknown processor $(uname -m)" ;;
  esac
  echo "${os}_$arch"
}

# default_cc <target>
default_cc() {
  case $1 in
    darwin_arm64) echo "clang -arch arm64 -mmacosx-version-min=12.0" ;;
    darwin_amd64) echo "clang -arch x86_64 -mmacosx-version-min=12.0" ;;
    windows_amd64) if [ "$host_os" = windows ]; then echo gcc; else echo x86_64-w64-mingw32-gcc; fi ;;
    *) echo cc ;;
  esac
}
# default_ar <target>
default_ar() {
  if [ "$1" = windows_amd64 ] && [ "$host_os" != windows ]; then echo x86_64-w64-mingw32-ar; else echo ar; fi
}

host=$(host_target)
host_os=${host%_*}
target=${1:-$host}
os=${target%_*}
arch=${target#*_}
case $target in
  windows_amd64 | darwin_arm64 | darwin_amd64 | linux_amd64) ;;
  *) die "unknown target $target; use windows_amd64, darwin_arm64, darwin_amd64 or linux_amd64" ;;
esac
cc=${CC:-$(default_cc "$target")}
ar=${AR:-$(default_ar "$target")}

build_libs
build_data
get_runtime
say "$target is ready in $TP/$target"

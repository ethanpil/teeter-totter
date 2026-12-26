# Building

Teeter Totter is a Go program with a Svelte interface and a few native libraries. The native parts come first; everything else depends on them.

## What you need

| | |
|---|---|
| All systems | Go (the version in `go.mod`), Node.js, bash, curl, tar, a C compiler |
| Windows | gcc from mingw-w64 (posix threads), Git Bash, and Visual Studio 2022 or newer for four runtime files |
| macOS | Xcode command line tools |
| Linux, for development | gcc, `libgtk-4-dev` and `libwebkitgtk-6.0-dev`. For Windows builds also `gcc-mingw-w64-x86-64` and `unzip` |

## Native parts

```sh
scripts/native.sh                 # for this computer
scripts/native.sh windows_amd64   # cross-build on Linux
```

The targets are `windows_amd64`, `darwin_arm64`, `darwin_amd64` and `linux_amd64`. On a Mac, both Mac targets can be built. The script takes one to three minutes the first time and a few seconds after that. It puts everything into `third_party/`, which is not committed:

| Path | Content |
|---|---|
| `<target>/lib`, `<target>/include` | static espeak-ng, LAME and dr_mp3, linked into the program |
| `<target>/runtime` | shared libraries to ship next to the program |
| `espeak-ng-data` | pronunciation data, the same for all targets |
| `downloads` | source archives, exactly as downloaded |

Every download is pinned by sha256, and the finished pronunciation data is too. To change a version, change it at the top of the script, run it, copy the sums that it prints once you have checked the files, and run `go run ./scripts/licences`.

Go does not notice when a static library changes. After such a change, raise `TT_NATIVE` in `cgo.go` or `mp3.go` of the package that uses the library.

`CC` and `AR` choose the compiler for the target, `HOSTCC` and `HOSTAR` the one for the program that makes the pronunciation data.

### Visual C++ files

`onnxruntime.dll` needs `msvcp140.dll`, `msvcp140_1.dll`, `vcruntime140.dll` and `vcruntime140_1.dll`, version 14.40 or later. Many Windows computers lack them or have an older version, so we ship them. On Windows the script copies them from Visual Studio. In a cross-build it prints a reminder, and that build must not be released without them.

## The app

```sh
go run ./build/starter                     # puts the bundled model into third_party/models
(cd frontend && npm ci && npm run build)   # the interface, embedded in the program
go build -tags production -o build/out/teeter-totter .
```

`-tags server` instead of `-tags production` builds the same app for an ordinary browser, at http://127.0.0.1:8080 (`WAILS_SERVER_PORT` changes the port). It is only meant for tests. Both know `-data <folder>` and `-self-test`.

After a change to a service in `internal/app`, install `wails3` with `scripts/wails.sh` and run `npm run bindings` in `frontend`.

## Tests

```sh
go vet ./... && go test ./... && go test -tags server .
cd frontend && npm run check && npm test && npm run e2e   # the interface, with a pretended Go side
```

- Tests that need a model are skipped unless `TT_MODELS` points to a folder with models.
- The sound tests that use real devices need a microphone that hears the speakers. On Linux, PulseAudio can pretend:

```sh
pulseaudio -n --exit-idle-time=-1 -L "module-null-sink sink_name=tt" -L module-native-protocol-unix &
pactl set-default-source tt.monitor
TT_AUDIO_LOOPBACK=1 go test -p 1 -run 'Loopback|Pause|Silent|Unplugged|Microphone' ./internal/sound ./internal/app   # one after another: they share the device
```

- Windows tests can be cross-built and run with wine:

```sh
CGO_ENABLED=1 GOOS=windows CC=x86_64-w64-mingw32-gcc \
  go test -c -ldflags '-extldflags=-static' -o sound.test.exe ./internal/sound
```

### Tests with the whole app

The tests in `e2e` start the real app, built with `-tags server`, and use it in Chromium with real models. A small HTTPS server on this computer plays Hugging Face and GitHub, so the download tests are quick and can break things on purpose.

```sh
cd e2e && npm ci && npx playwright install chromium
npm test
```

They need `frontend/dist`. The first run downloads about 700 MB of models to `third_party/test-models`. The tests of Chatterbox and Qwen3-TTS are skipped unless `TT_MODELS` has their files, which take 870 MB and 5.3 GB. Four variables change what happens:

| Variable | Meaning |
|---|---|
| `TT_MODELS` | folder with copies of Hugging Face repositories, used instead of downloading. Files that we made ourselves are in `<model>/<path>`, as in the models folder of the app |
| `TT_ASR` | speech recognition command, called with a file, the expected text and a language; it prints JSON with `text` and `wer` (word error rate). With it, the tests check what the clips say |
| `TT_AUDIO_LOOPBACK` | `1` if this computer has a sound device, real or pretended as above. Live sound must then work, and the tests that record a voice run too. They need `paplay`, and a default microphone that hears it. If the sound server is not found, set `PULSE_SERVER`, because the tests give the app a home folder of its own |
| `TT_SCREENSHOT` | `1` takes the picture of the README again, with `npm test -- screenshot`. It needs the files of all models |

## Release builds

| Step | Windows | macOS |
|---|---|---|
| 1. native parts | `scripts/native.sh windows_amd64` | `scripts/native.sh darwin_arm64` |
| 2. interface | `npm run build` in `frontend` | the same |
| 3. files beside the program | `build/stage.sh windows_amd64 <stage>` | `build/stage.sh darwin_arm64 <stage>` |
| 4. icon and WebView2 installer | `build/windows/resources.sh <res>` | |
| 5. package | `build/windows/package.sh` | `build/darwin/package.sh` |
| 6. try it | `build/windows/try.ps1 <setup.exe> <portable.zip>` | `build/darwin/try.sh <dmg>` |

Each script says at its top which variables it needs. On Linux, steps 1 to 5 for Windows work with `CC=x86_64-w64-mingw32-gcc` for step 5 only, and `TEST_BUILD=1` for step 3, because the Visual C++ files are missing there.

**Windows.** Link with `-ldflags '-extldflags=-static'`. Without it the program may need `libwinpthread-1.dll` from mingw.

**macOS.** Set `MACOSX_DEPLOYMENT_TARGET=12.0` for `go build`. The script sets the same minimum itself.

The program looks for its files in these places only (`internal/bundle`):

| | Shared libraries | `espeak-ng-data` |
|---|---|---|
| Windows | folder of the `.exe` | folder of the `.exe` |
| macOS | `Contents/Frameworks` | `Contents/Resources` |
| Linux | folder of the program, or `../lib/teeter-totter` | folder of the program, or `../share/teeter-totter` |

When it is started inside a source tree, it also finds `third_party/`.

The macOS bundle needs `NSMicrophoneUsageDescription` in its `Info.plist`; without it macOS ends the app when it asks for the microphone. Copy all files into the bundle first, then sign `libonnxruntime.dylib`, then the bundle. A file that is added after signing breaks the signature, and Macs with Apple silicon refuse to start unsigned programs.

The look of the dmg window is in `build/darwin/window.DS_Store`. `build/darwin/window.py` writes it.

`VERSION` must look like `0.1.0` or `0.1.0-beta.1`. `build/version.sh` checks that, and makes `0.1.0` and `0.1.0.0` of it for the places that take only numbers: the file version on Windows and `CFBundleShortVersionString` on a Mac.

**Every release** must have the source code of the app, espeak-ng and LAME attached. Their licences require us to offer it, and `licences/NOTICE.md` promises it. `build/release/sources.sh` collects the files. [RELEASING.md](RELEASING.md) explains how to publish a version.

## Continuous integration

`.github/workflows/ci.yml` runs all tests on Linux, and builds, installs, updates and starts the packages on Windows, Intel Macs and Macs with Apple silicon. `release.yml` calls it with a version, and publishes the packages that it made. The scripts must pass `shellcheck`, and the workflows `actionlint`.

Cache `third_party`, with the target and a hash of `scripts/native.sh` and `scripts/native/*` as the key, then run the script in any case: it checks the cache and repairs it. On Windows, run it with `shell: bash`.

The Intel Mac file of ONNX Runtime is our own build, because Microsoft no longer publishes one and other builds of 1.28 crash on processors without AVX-VNNI. `scripts/native/onnxruntime-mac-intel.sh` makes it, the workflow "ONNX Runtime for Intel Macs" publishes it in the release `native-2`, and `scripts/native.sh` downloads it.

## Licence texts

`go run ./scripts/licences` collects the licences of all Go and JavaScript packages in the app into `licences/`. It needs `frontend/node_modules`. Run it after changing a dependency; it stops at a licence it does not know, so that somebody checks it. The texts in `licences/native` are kept by hand, and those of word lists and built-in voices beside them.

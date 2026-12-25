# Teeter Totter

Try text to speech models on your own computer. No graphics card, no account, and nothing you type is sent anywhere.

![The main window: models and voices on the left, the text in the middle, the settings of the model on the right, the player and the history below](docs/screenshot.png)

- **Seven models so far.** Kitten TTS 2 Nano comes with the app, so it speaks right away. The others are downloaded when you ask for them: Piper (183 voices, 61 languages and accents), Kokoro (41 voices, which can be blended), Supertonic (31 languages, and it can laugh), Pocket TTS (seven languages), Phonon (42 English voices, and it speaks almost at once) and Chatterbox Nano (lively English with sounds such as a sigh, for faster computers).
- **Speaks with your voice.** Record 10 to 30 seconds or open a recording, and Pocket TTS and Chatterbox Nano copy the voice. The recording stays on your computer. Copy only your own voice, or one you have permission for.
- **Tells you what your computer can do.** Every model shows whether it fits in memory and how long it takes, and a built-in test measures the speed.
- **Checks your text** while you type: symbols a model cannot read, words it has to guess, sounds it does not have. Most findings have a button that fixes them.
- **Every clip is kept** as an MP3 or WAV file with its text and settings. If one part of a long text sounds wrong, make only that part again.
- **All controls of a model are there,** and each model gets its own settings back when you return to it.

Qwen3-TTS and side-by-side comparison are planned. See [the design](docs/DESIGN.md).

## Install

Get the file for your computer from the [Releases page](https://github.com/ethanpil/teeter-totter/releases).

| Your computer | File |
|---|---|
| Windows 10 or 11 (64-bit) | `…-windows-x64-setup.exe` |
| Windows, without installing | `…-windows-x64-portable.zip`. Unpack it first |
| Mac with Apple silicon, macOS 12 or later | `…-mac-apple-silicon.dmg` |
| Mac with an Intel processor, macOS 12 or later | `…-mac-intel.dmg` |

You need 4 GB of memory. The app is new and has been used on few computers so far, so please report what does not work.

### "Windows protected your PC" and other warnings

The app is not signed with a paid certificate, so Windows and macOS do not know who made it. The first start needs one more step.

**Windows.** When "Windows protected your PC" appears, choose **More info**, then **Run anyway**.

**Mac.** Drag Teeter Totter to Applications and open it. macOS refuses. Then open System Settings, Privacy & Security, scroll down and choose **Open Anyway**. On macOS 12 to 14 you can also Control-click the app and choose **Open**.

To make sure that your file is the one we published, compare its checksum with `SHA256SUMS.txt` on the Releases page:

```sh
certutil -hashfile Teeter-Totter-setup.exe SHA256   # Windows
shasum -a 256 Teeter-Totter.dmg                     # Mac
```

### Where your files are

| | Windows | Mac |
|---|---|---|
| Clips | `Music\Teeter Totter` | `Music/Teeter Totter` |
| Settings and downloaded models | `%LOCALAPPDATA%\Teeter Totter` | `~/Library/Application Support/Teeter Totter` |

Both folders can be changed in Settings, and the app never deletes a clip by itself. The version without an installer keeps its settings and models in the folder `data` beside the program.

Your own voices and their recordings are kept with the settings.

The internet is used for two things: downloading models, and looking for a new version of the app. The second can be turned off.

## Build it yourself

You need Go 1.26, Node.js 22, bash and a C compiler.

```sh
scripts/native.sh                                  # espeak-ng, LAME and ONNX Runtime
go run ./build/starter                             # the model that comes with the app
(cd frontend && npm ci && npm run build)
go build -tags production -o build/out/teeter-totter .
```

[docs/BUILDING.md](docs/BUILDING.md) has the details, the tests and the installers. [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) explains the code.

## Licence

GPL-3.0-or-later, see [LICENSE](LICENSE). The app contains the work of many others, listed in [licences/NOTICE.md](licences/NOTICE.md). Models and voices have licences of their own. The app shows them before a download and marks voices that are for personal use only.

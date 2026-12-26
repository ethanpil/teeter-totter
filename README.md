# Teeter Totter

Try text to speech models on your own computer. No graphics card, no account, and nothing you type is sent anywhere.

![The main window: models and voices on the left, the text in the middle, the settings of the model on the right, the player and the history below](docs/screenshot.png)

- **Eight models.** Kitten TTS 2 Nano comes with the app, so it speaks right away. The others are downloaded when you ask for them: Piper (183 voices, 61 languages and accents), Kokoro (41 voices, which can be blended), Supertonic (31 languages, and it can laugh), Pocket TTS (seven languages), Phonon (42 English voices, and it speaks almost at once), Chatterbox Nano (lively English with sound tags that do not always work, for faster computers) and Qwen3-TTS (ten languages, for faster computers with 6 GB of memory or more). You tell Qwen3-TTS in your own words how to speak, or describe a voice that it invents.
- **Speaks with your voice.** Record 10 to 30 seconds or open a recording, and Pocket TTS and Chatterbox Nano clone the voice. The recording stays on your computer. Clone only your own voice, or one you have permission for, and never to deceive.
- **Compares up to four voices.** They read the same text, one after another. Then you switch between the clips while they play, and see how long each took and how much memory it needed.
- **Tells you what your computer can do.** Every model shows whether it fits in memory and about how long it takes, and a built-in test measures the speed.
- **Checks your text** while you type: symbols a model cannot read, words it has to guess, sounds it does not have. Most findings have a button that fixes them.
- **Every clip is kept** as an MP3 or WAV file with its text and settings. If one part of a long text sounds wrong, regenerate only that part.
- **All controls of a model are there,** and each model gets its own settings back when you return to it. A voice with its settings can be saved as a preset.

Why it is made this way is in [the design](docs/DESIGN.md).

## Install

Get the file for your computer from the [Releases page](https://github.com/ethanpil/teeter-totter/releases).

| Your computer | File |
|---|---|
| Windows 10 or 11 (64-bit) | `…-windows-x64-setup.exe` |
| Windows, without installing | `…-windows-x64-portable.zip`. Unpack it first |
| Mac with Apple silicon, macOS 12 or later | `…-mac-apple-silicon.dmg` |
| Mac with an Intel processor, macOS 12 or later | `…-mac-intel.dmg` |

You need 4 GB of memory. The app is new and has only run on test servers so far, so please [report what does not work](https://github.com/ethanpil/teeter-totter/issues/new?template=bug_report.yml). The page of each release says what has not been tested yet.

### "Windows protected your PC" and other warnings

The app is not signed with a paid certificate, so Windows and macOS do not know who made it. The first start needs one more step.

**Windows.** When "Windows protected your PC" appears, choose **More info**, then **Run anyway**. The setup needs no administrator rights. Computers with Windows 11 that have Smart App Control switched on block every unsigned app, without an exception for a single one.

**macOS 15 or later.** Drag Teeter Totter to Applications and open it. macOS refuses. Close the message, open System Settings, Privacy & Security, scroll down and choose **Open Anyway**. The button is there for about an hour.

**macOS 12 to 14.** Drag Teeter Totter to Applications. Control-click it there in the Finder, choose **Open**, and **Open** once more.

To make sure that your file is the one we published, compare its checksum with `SHA256SUMS.txt` on the Releases page:

- Windows: `certutil -hashfile Teeter-Totter-0.1.0-beta.1-windows-x64-setup.exe SHA256`
- Mac: `shasum -a 256 Teeter-Totter-0.1.0-beta.1-mac-intel.dmg`

### Where your files are

| | Windows | Mac |
|---|---|---|
| Clips | `Music\Teeter Totter` | `Music/Teeter Totter` |
| Settings and downloaded models | `%LOCALAPPDATA%\Teeter Totter` | `~/Library/Application Support/Teeter Totter` |

Both folders can be changed in Settings, and the app never deletes a clip by itself. The version without an installer keeps its settings and models in the folder `data` beside the program.

Your own voices and their recordings are kept with the settings. A new version uses the same folders: install it over the old one, or on a Mac replace the app in Applications. Uninstalling leaves your clips, voices and settings alone, and asks before it deletes downloaded models. On a Mac, drag the app to the Trash; the folders above stay until you delete them.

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

GPL-3.0-or-later, see [LICENSE](LICENSE). The app contains the work of many others, listed in [licences/NOTICE.md](licences/NOTICE.md). Models and voices have licences of their own. The app shows them before a download and marks voices with "Personal use only".

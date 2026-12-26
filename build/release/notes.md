Teeter Totter speaks text with voice models that run on your own computer. No graphics card, no account, and nothing you type is sent anywhere. One small English model comes with the app, so it speaks right away. The app downloads the others when you ask for them.

This is the first public test version. It works in our automatic tests, but it has not run on anybody's own computer yet. Please expect faults, and tell us about them.

## What it can do

- **Eight models**, from a tiny one that speaks at once to Qwen3-TTS, which follows written instructions. The app says which of them your computer can run.
- **Compare** up to four voices with the same text, and see how long each took and how much memory it needed.
- **Your own voice**, copied from a recording of 10 to 30 seconds. The recording stays on your computer.
- **Presets** keep a voice with its settings under a name.

## Which file do I need?

| Your computer | File |
|---|---|
| Windows 10 or 11 (64-bit) | `Teeter-Totter-@VERSION@-windows-x64-setup.exe` |
| Windows, without installing | `Teeter-Totter-@VERSION@-windows-x64-portable.zip` |
| Mac with Apple silicon (M1 or later), macOS 12 or later | `Teeter-Totter-@VERSION@-mac-apple-silicon.dmg` |
| Mac with an Intel processor, macOS 12 or later | `Teeter-Totter-@VERSION@-mac-intel.dmg` |

You need 4 GB of memory, and 6 GB for Qwen3-TTS. Not sure which Mac you have? Choose **About This Mac** in the Apple menu: it names either an Apple chip or an Intel processor. The other files below are only for programmers.

## The first start

The app is not signed with a paid certificate, so Windows and macOS warn you about it. That is expected. Go on only if you got the file from this page.

**Windows 10 and 11**
1. The browser may say that the file is not commonly downloaded. Choose to keep it.
2. Open the file. When "Windows protected your PC" appears, choose **More info**, then **Run anyway**.
3. The setup needs no administrator rights. For the ZIP: unpack all of it first, then open `teeter-totter.exe`.

Some computers with Windows 11 have Smart App Control switched on. It blocks every app that is not signed, and it has no exception for a single app. Teeter Totter cannot run there unless you turn Smart App Control off in the app Windows Security. We do not advise that just for this app.

**macOS 15 or later**
1. Open the dmg and drag Teeter Totter to Applications.
2. Open it from Applications. macOS refuses. Close the message, but do not move the app to the Trash.
3. Open **System Settings**, then **Privacy & Security**. Scroll down to Security and choose **Open Anyway**. The button is there for about an hour after you tried to open the app.
4. Confirm, and enter your password.

**macOS 12 to 14**
1. Open the dmg and drag Teeter Totter to Applications.
2. In the Applications folder in the Finder, hold Control and click the app, then choose **Open**.
3. Choose **Open** once more.

macOS remembers your answer until you install another version.

## Is my file complete?

`SHA256SUMS.txt` below has a checksum for every file. Calculate the one of your file and compare:

- Windows, in the app Terminal or Command Prompt: `certutil -hashfile Teeter-Totter-@VERSION@-windows-x64-setup.exe SHA256`
- Mac, in the app Terminal: `shasum -a 256 Teeter-Totter-@VERSION@-mac-intel.dmg`

If you use the GitHub command line program, `gh attestation verify <file> --repo ethanpil/teeter-totter` proves that GitHub built the file from the source code here.

## Not tested yet

- Nobody has listened to the clips. A speech recognition program checked that the words are right, not that they sound good.
- Nobody has recorded a voice with a real microphone. The tests used a pretended one.
- All versions, for Windows and for both kinds of Mac, have only run on GitHub's build servers. Nobody has tried them on a computer of their own.
- Speed and memory of a model are estimates until you test the model on your computer in the app.

## Something does not work?

[Report it here](https://github.com/ethanpil/teeter-totter/issues/new?template=bug_report.yml). Please attach the log. It may contain names of files and folders, and with them your user name, so have a look at it first.

- Windows: press Windows+R and enter `%LOCALAPPDATA%\Teeter Totter`. The file is `log.txt`.
- Without installing: `data\log.txt` beside the program.
- Mac: in the Finder, choose **Go**, **Go to Folder**, and enter `~/Library/Application Support/Teeter Totter`. The file is `log.txt`.

## Source code and licences

Teeter Totter is free software under the GNU GPL, version 3 or later. `Teeter-Totter-@VERSION@-source.tar.gz` is its source code, with the scripts that build everything. `espeak-ng-….tar.gz` and `lame-….tar.gz` are the source code of these two libraries as they were built into the app. `Teeter-Totter-@VERSION@-licences.zip` has the licence texts of all parts.

The files `go.mod` and `frontend/package-lock.json` in the source code name the exact version of every other library in the program, which you can get from proxy.golang.org and registry.npmjs.org. The app also comes with [ONNX Runtime](https://github.com/microsoft/onnxruntime) (MIT licence), which contains [Eigen](https://github.com/eigen-mirror/eigen/tree/1d8b82b0740839c0de7f1242a3585e3390ff5f33) (MPL 2.0) with two small patches that are in the source code of ONNX Runtime.

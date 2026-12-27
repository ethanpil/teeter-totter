# Teeter Totter: design

Status: all four stages of the build order (section 8) are built. The first test version is not published yet.
Facts checked 25 December 2026. The speed and memory figures were measured on one Linux computer, with two processor threads, and with four for Qwen3-TTS.

## 1. What it is

A free, open-source desktop app for trying text-to-speech models on ordinary and older computers, with no GPU. It is built first for a TTS hobbyist who likes to tinker, so model controls and speed/memory figures are always visible.

- **Main job:** try models and voices, compare them, export clips. It also handles one long text file reliably.
- **Not in v1:** audiobook projects, chapters, timeline editing, several speakers in one script, command line or API.
- **Online use:** only to download models and check for updates (the update check can be turned off). No accounts, analytics or cloud voices.

## 2. Design tree

```
Teeter Totter
├─ Foundations
│  ├─ Name and logo ...... Teeter Totter; `assets/teeter-totter-icon.svg`
│  ├─ User ............... you first: hobbyist/tinkerer
│  ├─ Release ............ free, GPLv3, public repo `teeter-totter`
│  │  ├─ Pronunciation ... espeak-ng is allowed (it is GPL)
│  │  └─ Signing ......... none; download page explains the warnings
│  ├─ Platforms .......... Windows + Mac together
│  │  ├─ Windows ......... 10 or later, 64-bit; installer + no-install ZIP
│  │  ├─ Intel Mac ....... macOS 12 or later
│  │  └─ Apple Silicon ... macOS 12 or later; "beta" until used on a real one
│  └─ Minimum memory ..... 4 GB
├─ Engine
│  ├─ Go + Wails v3, one engine directly on ONNX Runtime
│  ├─ One model loaded at a time
│  └─ Models described by files → the screen builds itself
├─ Models (8)
│  ├─ Downloads .......... GitHub Releases / Hugging Face, each backs up the other
│  ├─ Fit check .......... memory blocks, speed only warns
│  └─ Licences ........... badges, filter, terms shown before download
├─ Main screen
│  ├─ Model controls ..... dropdowns, sliders, switches per model
│  ├─ Switching models ... settings kept and restored
│  ├─ Tags ............... helper buttons, conversion, highlighting
│  ├─ Text check + Debug
│  └─ Compare ............ up to 4 voices
├─ Voice cloning ......... Pocket + Chatterbox share one recording
├─ Files
│  ├─ In ................. .txt, .md
│  └─ Out ................ MP3 or WAV, history folder, disk space warning
└─ Open: several speakers in one script (after v1)
```

## 3. Models

| Model | Why it's in | Languages | Download | Special controls | Watch out for |
|---|---|---|---|---|---|
| **Kitten TTS 2 Nano** | Tiny; comes with the installer (English) | 8 | 9–17 MB per language | Voice, speed | No tags or cloning |
| **Piper** | Fast, widest choice of voices | 59 language folders | 63–79 MB per typical voice | Speed, variety, sentence pauses, speaker, phonetic spelling | Voice licences vary |
| **Kokoro 82M** | 41 voices, voice blending; its Japanese and Chinese voices are left out | 6 | 347 MB; the small one 104 MB | Speed, blending, phonetic spelling | Took about 3x the audio length on a Raspberry Pi 4 |
| **Supertonic 3** | 31 languages, sound tags | 31 | 136 MB; the full one 401 MB | Steps, speed, blending, tags `[laugh]` and `[breath]` | Discontinued. We measured about 400 MB of memory (full: 700 MB); the maker reports 2 GB |
| **Pocket TTS** | Voice cloning | 7 | 136 MB per language; the small and tiny ones (English only) 39 and 19 MB; 20 MB more for cloning | Cloning, blending, variety, steps, how it ends | No speed control or tags. We measured up to 700 MB of memory (small: 500 MB, tiny: 400 MB) |
| **Phonon 31M** | Speaks almost at once; 42 voices with a manner of their own | English | 92 MB; the small one 69 MB | Speed from 0.85 to 1.35, blending, variety, seed | No tags or cloning. About 500 MB of memory (small: 370 MB) and 0.3 times the audio length. A second processor thread makes it slower, so it gets one |
| **Chatterbox Nano** | Sound tags and cloning | English | 702 MB; the full one 1.3 GB. For cloning 167 MB more (full: 552 MB) | Cloning, seven tags, variety, fast mode, seed | No longer updated. The slowest: 1.5 times the audio length (full: 1.8). 1.4 GB of memory (full: 2.4 GB), also while it takes in a new recording. Most tags work only now and then. `[shush]` is the best; `[sigh]` fails about half of the time |
| **Qwen3-TTS 1.7B** | Follows a written speaking style | 10 | 2.9 GB; both voice types 5.3 GB | Speaking style or voice description, variety, seed | No tags or cloning. 2.7 GB of memory, so a computer with 4 GB cannot run it. About 3 times the audio length. No live sound: a part is heard when it is finished |

- **Qwen3-TTS** has two voice types, which share some files. "Ready-made voice" (9 voices that follow a speaking style) is suggested first; "Described voice" makes a voice from a description. It makes it again for every part of a long text, so the voice may change, and the text check says so. The app keeps the speaking style and the description apart. The language model and the decoder are loaded in turn, because both together would need much more memory.
- **Chatterbox Nano stays only if** it takes no more than three times the audio length on your i5 and its main tags sound right to you. Both are still to be tried.
- **The small Chatterbox** needs a processor with AVX2 (Intel and AMD, from about 2013 to 2015) or DOTPROD (Apple silicon). On others the app recommends the full one, which is faster there.
- **Model size:** Full, Small or Tiny. The app recommends one from speed results on that computer, and you can choose another. Small files are not always faster.
- **Non-commercial voices** (at least 22 of Piper's 190) carry a "Personal use only" badge and can be filtered out. Four voices of Pocket are left out, because their licences do not clearly allow every use.
- **Piper covers Hebrew** through one voice (personal use only). Hebrew is written without vowels, so the app downloads a 21 MB helper model with that voice to add them. Seven Japanese, Chinese, Thai and Lithuanian Piper voices stay hidden, because each needs its own language tool.
- **Supertonic's licence** has use restrictions that must be passed on, so its terms appear before download.

### Downloads

- Each file is locked to an exact version and verified after download. Interrupted downloads resume.
- Supertonic and community-made versions come from our GitHub Releases first, with Hugging Face as backup. Officially maintained models do the reverse.
- We copy only models whose licences allow it.
- Models live in the per-user app folder, which can be moved to another drive. The app shows the space each one uses, with a delete button.

### Will it run on this computer?

- **Not enough total memory:** blocked, with the reason and a model that fits. No override. The rule is the model's peak memory plus 2 GB must fit in total RAM.
- **Not enough free memory right now:** paused, with how much is needed and free, and "Close some apps."
- **Slow processor:** allowed, with an honest time estimate.
- The speed and memory test is **built into the app**, not a separate program. Until a model has been measured on that computer, the app uses the published figure and puts "about" in front of it. A test can raise the memory figure but never lowers it below the published one, because the test text is short and memory of an earlier model is reused.
- Settings has a **"Check again"** button for this computer. The app also offers it if it notices at launch that memory or processor has changed.

### Adding models later

Each model has a description file listing its downloads, memory needs, voices, controls and tags. The screen builds itself from that file. A new voice or version of a known model needs only a file, which can be dropped into a folder. A new type of model also needs Go code.

## 4. Main screen

- **Left:** models and voices. **Middle:** text, with the text check panel below. **Right:** the current model's controls, speed, memory and licence. **Bottom:** player and history.
- **Logo:** `assets/teeter-totter-icon.svg` is the app icon on Windows and Mac, and the logo inside the app.
- Customised Bootstrap 5, built with Svelte. Theme is **Auto, Light or Dark**. English only in v1.
- A filename box sits beside Generate. Blank means an automatic name from the model, voice and first few words.

### Switching models

- Text, language and speed carry over where the new model supports them.
- Model-only settings are remembered per model and come back when you return.
- The last voice used with that model is restored; otherwise the closest match by language and gender is picked.
- A cloned voice stays chosen when you visit a model that cannot clone and come back. It also comes back after a blend is switched off. It carries over between Pocket and Chatterbox.
- A short note tells what the screen does not show by itself: an own voice that the new model cannot use, or a language it lacks.

### Every setting is reachable, nothing is filtered

- **No word filter.** The app never blocks, bleeps, softens or warns about profanity or any other wording, and neither does the text check. The pronunciation check must not single out swear words.
- If a model or its reference code limits or alters what is said (a word filter, a safety rule, a watermark), the app leaves that step out, or offers it as a switch and says what it does. A model that simply never learned a word cannot be fixed by a switch.
- **Every knob a model has becomes a control**, including the ones upstream hides in command-line flags or constants (temperature, top-k, top-p, repetition penalty, steps, end-of-speech threshold, noise, length limits, seed). Common ones are shown first, the rest under Advanced, each with its default, a safe range and a reset.
- **Everything the app itself does to text or sound has a switch**: tidying text, converting tags, trimming silence, pauses between parts, and evening out the volume of a cloning recording. Off means the model gets exactly what was typed.

### Tags, pauses and pronunciation

- Typed tags are only for things that happen mid-sentence. Everything else is a control.
- Helper buttons insert tags at the cursor, with a tip where one is needed. Only tags heard working are shown.
- On switching models, tags with an equivalent are converted for the model. The rest are highlighted and left out of the speech, but never deleted from the text.
- `[pause 1s]` works with every model.
- A personal pronunciation list applies to every model. Piper and Kokoro also accept phonetic spelling (IPA).
- English text is tidied before speaking (prices, dates, abbreviations, web addresses). This can be turned off.

### Text check panel

Updates as you type, needs no LLM, offers one-click fixes where possible, and warns without blocking.

- **Tags:** unsupported, misspelled, unclosed
- **Characters:** unreadable by this model, emoji, hidden characters from pasted text
- **Language:** doesn't match the voice (less reliable on short text)
- **Pronunciation:** words not in the dictionary
- **Awkward text:** web addresses, ALL CAPS, missing punctuation, too short or too long
- **Voice:** a described voice that may change between parts
- **Estimates:** audio length, time to generate, file size

A **Debug** tab shows exactly what the model received, plus phonemes, settings, timing, memory and errors. It is for testers, so a switch in Settings turns it on, together with "Show debug report" for a clip, the folder for own model files and the switch "Keep sound tags".

### Compare and presets

- **Compare** runs one text through up to four voices, one after another, and shows the clips side by side with speech length, speed and memory, all measured while they were made. Each is a model with its size or voice type, language, voice, settings and speaking style. It comes from the main screen, a preset or a clip in the history.
- Before the start, each voice says what is missing and what can be done, and when the model gets a different text than the others. One that cannot be made or fails does not stop the rest. Stopping keeps what is finished.
- Clips can be played one after another, or switched at about the same place in the text. Louder clips are turned down to the quietest one while listening. This is a switch, and the files stay as they are.
- The clips are ordinary clips in the history. A comparison can be opened again from there, and the settings of the best one can be taken over to the main screen.
- **Presets** store model, size or voice type, language, voice, settings and speaking style under a name, never the text. One whose model or voice is gone says so. Every clip in the history can also reload its settings.

### Long texts

Split at sentences, playing as soon as the first part is ready, with progress and time remaining. Stopping keeps finished parts, and so does a crash: the next start saves them. One bad part can be regenerated alone. When a model does not find the end of a part, or says nothing, the part and its clip are marked "Words may be missing" until that part is regenerated.

## 5. Voice cloning

1. Record from the microphone, or upload a WAV or MP3 of about 10–30 seconds.
2. The app checks for noise, clipping, low volume and cut-off endings.
3. Tick a box confirming the voice is yours or you have permission.
4. Name it, and play a preview. Up to three recordings can be compared.

The original recording is kept so one voice works in both Pocket and Chatterbox. Voices stay on the computer and can be renamed or deleted. No watermark is added. Recordings that were not saved are kept until they are deleted, also when the app closes during a recording.

**English script (about 25 seconds):**

> Every morning I walk down to the harbor with a hot coffee and watch the fishing boats come in. The air is usually cool, and the gulls make quite a noise. Do I ever get tired of it? Not really. There's something joyful about a small, ordinary routine, and I think you'd enjoy it too. Come along next week, and I'll show you.

Translated scripts cover Pocket's other six languages. One tip is shown: "Quiet room, no echo".

## 6. Files and saving

- **In:** `.txt` and `.md` (Markdown symbols removed).
- **Out:** MP3 (128 kbps mono, adjustable) or WAV. The model and voice are saved in the MP3's details.
- **History folder:** every clip is saved to one dedicated folder you choose, with its settings. "Save a copy" puts one elsewhere. **Nothing is ever deleted automatically.**
- **Disk space:** free space is always shown. The app warns before a run or download expected to exceed it.
- **Updates:** the app says a new version exists and links to it. It never installs anything itself.

## 7. Technical choices

| Part | Choice | Reason |
|---|---|---|
| App shell | Wails v3, exact version locked | Stable since October 2026 |
| Go | 1.26 | 1.27 would need macOS 13 |
| ONNX Runtime | 1.28.x to start; sherpa-onnx's build on Mac | Microsoft dropped Intel Macs, and its newest Mac build needs macOS 14 |
| Go to ONNX Runtime | `yalue/onnxruntime_go`, version matched to the runtime | Active; one engine for every model |
| Pronunciation | espeak-ng where a model needs it | Widest language coverage |
| MP3 | LAME | Better quality than the pure Go encoder |
| Text box | A code-style editor (CodeMirror) | Highlights tags now, and leaves room for smart markup later |
| Builds | GitHub's Windows, Intel Mac and Apple Silicon machines | Building on each system is safer than cross-building |

## 8. Build order

1. **Main app** with Piper, Kitten and Kokoro: downloads, fit check with built-in speed test, saving, history, text check panel
2. **Supertonic, Pocket and voice cloning**
3. **Phonon and Chatterbox**
4. **Qwen3-TTS**, Compare, presets and packaging

You test on the 2019 MacBook Pro (Intel) and the Core i5 Windows 10 PC, and we adjust as we go.

## 9. Risks

- **Speed on old computers is unproven.** No benchmarks on old PCs were found. The speed test in the app will give the first real numbers.
- **Intel Macs depend on one outside project** for ONNX Runtime.
- **Community-made model versions** (Phonon, Pocket, Chatterbox, Kokoro, Supertonic, Qwen) could contain faults. Copies protect against removal, not bugs.
- **Phonon, Chatterbox and Qwen3-TTS need the most code of our own,** so faults are most likely there.
- **Unsigned apps show warnings,** and some Windows PCs may block them.

## 10. Left open on purpose

**Several speakers in one script.** Either smart markup in the editor or a dropdown per block. It is not in v1. Text is handled in parts internally, so either can be added without a rewrite.

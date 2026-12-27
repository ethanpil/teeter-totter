# Architecture

Read `DESIGN.md` for what the app does. This file says how the code is divided, and the rules every part follows.

## Layers

```
frontend/ (Svelte 5)  ──Wails bindings──▶  internal/app   (services: thin, no logic worth testing twice)
                                             │
      internal/synth  jobs, sections, one loaded model, joining, progress
      internal/library  history folder, clips, redo data
      internal/voices  cloned voices            internal/fit  memory rule, measurements, time estimates
      internal/presets  setups under a name
      internal/catalog  specs → ModelStatus      internal/download  mirrors, resume, sha256
      internal/text  markup, tidying, splitting, text check
                                             │
      internal/engines/<name>   one package per model family, implements core.Engine
      internal/ort  espeak  lame  sound  sysinfo   (native code lives only here)
                                             │
      internal/core   shared types; imports nothing from the app
catalog/*.json   model descriptions, embedded
```

Imports go downwards only. Engines never import `synth`, `app`, `download` or each other; what several engines need lives in `internal/engines/enginekit`: finding model files, reading and blending voices, seeded noise, the word pieces of Pocket, Phonon, Chatterbox and Qwen, and keeping what was computed from a recording.

## Text markup (one form for every model)

| Typed | Meaning |
|---|---|
| `[laugh]` | a sound tag; `<laugh>` is accepted too. `internal/text` turns it into the model's own form, or leaves it out if the model has none |
| `[pause 1s]`, `[pause 500ms]` | silence added by the app, any model, 0.05 to 60 s |
| `[word](/ipa/)` | exact pronunciation; models without phonemes get the plain word |
| `[anything else]` | ordinary text; the text check warns that it is read aloud |

The text in the editor is never changed by switching models.

Two fields of a model description say what it needs from the processor. `threads` is for a model that gets slower with more threads; what the person chooses in the settings comes first. `needs` of a variant names processor features, any one of which is enough. Without them `internal/fit` recommends another variant, and no published speed is shown.

The variants of a model are normally the same thing in different sizes. A variant with `voiceDesign` does something else: it has no ready-made voices, and the instruction describes the voice and is required. Ask `ModelSpec.DesignsVoice` and not the capabilities of the model. `defaults` of a variant replaces the defaults of controls.

A model that misreads digits sets `spellNumbers` in its catalog options. `internal/text/numbers` then writes numbers out in the language that is spoken. `misreadsNumbers` lists the languages where the text check warns about digits, because `numbers` cannot spell them. A voice that was trained on letters instead of sounds has the option `letters`, and the text check warns about everything else that people would say.

## From click to clip

1. The screen sends a `core.SynthRequest`.
2. `text.Plan` parses markup, applies the pronunciation list, tidies the text, and splits at sentences into sections sized by `spec.chunk`.
3. `synth` checks fit and disk space, loads the engine if needed (one model at a time), and calls `Speak` for each section.
4. Audio is played as it arrives and written to section files. Sections are joined, encoded and saved to the history folder. Until then `unfinished.json` beside the section files names what is done, so that the next start can save it after a crash, or when the finished clip could not be saved.
5. `job` events carry progress. The clip keeps the request, the section times and seeds, so one section can be made again. The screen calls a section a **part**.

## Compare and presets

1. A `core.Setup` is a `SynthRequest` without the text and without the switches of the app. A preset is a `Setup` with a name, one file each in the folder `presets` of the data folder. A file that cannot be read stays where it is and is listed as damaged.
2. `Runner.Outlook` says whether a request can be made, what is in the way (`core.Trouble`), what the model would receive and how long it would take. Compare and the list of presets both use it.
3. `Runner.Compare` queues one clip for each voice. They share a group id, which is in every `JobUpdate` and `Clip` along with the place from 1 to 4. `Cancel` takes a job or a group. There is no other record of a comparison: the history has all of it.
4. A model that the next clip cannot use is unloaded before its memory is measured, and what the app used before the load does not count. The figure still changes by up to a third from run to run, because freed memory is used again, so only a large difference gets the badge "Lowest".
5. In the frontend `state/compare.svelte.ts` gets the updates that have a group, `state/jobs.svelte.ts` all others.

## From recording to voice

1. `voices.Booth` records from a microphone, or `voices.Shelf` copies a WAV or MP3 file. Both give a **take**, which the screen calls a recording: the untouched recording, the language of the text that was read, and what was found wrong with it. A microphone that sends nothing for 2 seconds counts as unplugged, because the system does not always say so. Takes are in the folder `takes` of the data folder until they are discarded or become a voice.
2. `SynthRequest.Clone` names who speaks: the id of a voice, or `take:<id>` and `take:<id>:level` to try a take before it is saved. `VoiceService.Preview` speaks such a request into the folder `previews`, which is emptied at start and end; it does not touch the history.
3. A voice is a folder in `voices` with the original recording, a copy prepared for the models and `voice.json`. It is only made when the person confirmed the permission.
4. An engine with `capabilities.cloning` gets the prepared copy in `core.Input` and may keep what it computes from it beside it. The voice may be deleted meanwhile, so the engine must not create that folder again (`store.WriteInFolder`); what a crash leaves behind is removed at start. Catalog files marked `cloning` are downloaded only when a cloned voice is used.
5. While the microphone is on, nothing is played.

## Rules

- **Paths:** nothing is written outside the data folder, the models folder and the history folder. History files are never deleted unless the user asks. Writes are atomic (temporary file, then rename).
- **Files from outside** (model specs, downloads, recordings) are untrusted: validate sizes, reject paths that leave the folder, verify sha256 before use.
- **Errors for people** are `core.UserError` with a plain sentence that says what to do. `errorForPage` in `main.go` finds that sentence also in a wrapped or joined error. The screen adds the title and keeps the technical cause under "Details". What a model noticed while it spoke is on the Debug tab, which is switched on in Settings.
- **Cancel** must take effect within about a second, even inside an ONNX run (`RunOptions.Terminate`). ONNX Runtime cannot stop loading a model, so a cancelled load goes on in the background and is thrown away. `ort.Settled` waits for that, and the next load does too.
- **Memory:** destroy every tensor; do not keep two models loaded. An engine whose networks are too large together loads them in turn, as `qwen` does, and calls `sysinfo.ReleaseMemory` in between.
- **Privacy:** ONNX Runtime telemetry is disabled at start. The only network use is `internal/download` and the update check.
- **No guessing in the UI:** a figure that was not measured on this computer has "about" in front of it.
- **Tests:** pure logic has table tests. Engines have golden tests that run without model files, and a real-speech test that is skipped when the model is not in `$TT_MODELS`.
- **The whole app** is tested in `e2e`, which drives a real build with real models in a browser.
- Windows, macOS (Intel and Apple Silicon) and Linux must all compile. Linux is for development and CI only.

## Text

For everybody who adds a model or a screen.

- No text by default. If a control is clear from its name and place, it gets no help.
- Buttons and labels have 1 to 3 words, status 1 to 5, help 8 at most. Sentence case, no exclamation marks.
- Facts are short labels joined by " · ", such as "Fast · 8 languages". That is also the form of `tagline` and `description` in a catalog file.
- An error is a title, "Couldn't save the clip", and a message with the cause and what to do, "The disk is full. Free some space and try again." Read them together: neither repeats the other. Technical text belongs under "Details" or in the log.
- Say a thing once. Never drop a warning about lost data, cost, privacy or a licence, but keep it short.
- Every control has a name for screen readers, also when it shows only an icon. A button that cannot be used now stays reachable (`aria-disabled`) when its tip says why.
- One name for each thing:

| Name | Not |
|---|---|
| clip, part, model, Text check, issue | audio, section, engine, linter, finding |
| Generate, Regenerate part | make, create, make again |
| History, History folder, Models folder | library, output folder |
| Model size: Full, Small, Tiny | version, quality, compressed. "Version" is only for releases of the app |
| Voice type: Ready-made voice, Described voice (Qwen3-TTS) | version, CustomVoice, VoiceDesign, invented voice |
| Voice 1 to 4 (in Compare) | choice |
| Low, Medium, High quality | lowest, x_low |
| Ready-made voices, My voices, Add voice | own voices |
| clone a voice, recording | copy a voice, take |
| Play sample (of a voice), Preview (your text), Play (a clip) | hear, listen |
| Delete (gone for good), Remove (off a list) | discard, forget |
| Stop (running work), Cancel (a dialog), Keep (answer to "Delete?") | abort |
| Variety, Rhythm variety, Longest part, Pause between parts, Length limit | expressiveness, temperature, silence |
| Top P, Top K, Repetition penalty, Seed | |
| Tidy text (the app), Prepare text and Write out numbers (a model) | normalize |
| Even out volume | loudness |
| sound tag, pause, Add pronunciation, Sounds like, IPA | effect, teach, phonetic spelling |
| Personal use only, Licence unclear | non-commercial |
| about 5 s, 9 GB free | estimated, ~ |

## Building

`scripts/native.sh` builds or downloads the native libraries into `third_party/<goos>_<goarch>/` (not committed). See `docs/BUILDING.md`.

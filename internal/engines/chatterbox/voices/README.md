# Built-in voices of Chatterbox Nano

Chatterbox Nano has no voice files. These are what its encoder makes of a recording, in the format described in `voice.go`.

| File | Made from | Licence |
|---|---|---|
| `bill_boerst.bin` | `voice-zero/bill_boerst.wav`, sha256 `be4815e4fb760ba1b78117545a260cce4a4c124c7657bc5c6127a0fef8ba661f` | CC0 1.0 |
| `caro_davy.bin` | `voice-zero/caro_davy.wav`, sha256 `40c692c005a0268a7a5b6ebae348077d3dca6a86eb6b12bd36e343bbcd71b5f6` | CC0 1.0 |
| `peter_yearsley.bin` | `voice-zero/peter_yearsley.wav`, sha256 `fbb3920fda7ae26a5a8b317ffcae1d55c0bd5d89d075205f5a52b1e924b83f51` | CC0 1.0 |
| `stuart_bell.bin` | `voice-zero/stuart_bell.wav`, sha256 `00c7baeb2fb7a8c1c6198e045b5e853a7ccc04002a51a09b4be3dd7c96994f73` | CC0 1.0 |
| `resemble.bin` | `conds.pt` of [ResembleAI/chatterbox-nano](https://huggingface.co/ResembleAI/chatterbox-nano), commit `71ccd1d0081b430592cea481f4307e764e07bc64` | MIT, Copyright (c) 2025 Resemble AI |

The recordings are in [kyutai/tts-voices](https://huggingface.co/kyutai/tts-voices), commit `323332d33f997de8394f24a193e1a76df720e01a`. They are from [Voice-Zero](https://github.com/OwenTyme/voice-zero), a collection of readers of LibriVox. The first four files are the same as what the app makes when somebody copies a voice from these recordings with the full size version. A test compares them: `TestBuiltInVoicesAreCopies`.

Resemble AI does not say who speaks in its example.

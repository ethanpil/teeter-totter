# Notices

Teeter Totter is free software under the GNU General Public License, version 3
(see LICENSE). It contains the work of others, listed here. The full licence
texts are in this folder.

Models, and the voices that are downloaded, are not part of the app. Each has its
own licence, which the app shows before the download.

The source code of espeak-ng and LAME, and the script that builds them, are
published with every release of Teeter Totter.

## Native parts

| Name | Version | Licence | Text |
|---|---|---|---|
| espeak-ng and its data<br>Pronunciation. https://github.com/espeak-ng/espeak-ng | commit 724808c5a83f9ef95fdd0db886ba7ba537ff224a | GPL-3.0-or-later | [espeak-ng.txt](native/espeak-ng.txt) |
| LAME<br>MP3 encoder. https://lame.sourceforge.io | 3.100 | LGPL-2.0-or-later | [lame.txt](native/lame.txt) |
| ONNX Runtime<br>Runs the voice models. https://onnxruntime.ai. The file for Apple silicon was built by the sherpa-onnx project (sherpa-onnx-go-macos v2.0.4), the one for Intel Macs by Teeter Totter. | 1.28.3; on Apple silicon 1.28.2 | MIT | [onnxruntime.txt](native/onnxruntime.txt) |
| dr_mp3<br>MP3 decoder, based on minimp3. https://github.com/mackron/dr_libs | commit aec2dd20667f54acfdb66031217df6d240f56c52 | Public domain or MIT-0 | [dr_mp3.txt](native/dr_mp3.txt) |
| miniaudio<br>Playback and recording, part of malgo. https://miniaud.io | 0.11.26 | Public domain or MIT-0 | [miniaudio.txt](native/miniaudio.txt) |
| Piper<br>Its text handling was rewritten in Go. https://github.com/OHF-Voice/piper1-gpl | commit d38c23a6bfcd8f35341a01f44136883a622402bd | GPL-3.0-or-later | [piper.txt](native/piper.txt) |
| Nakdimon<br>Hebrew vowels. Its tables are in the app; its model is downloaded with the Hebrew voice. https://github.com/elazarg/nakdimon | copy in Piper | MIT | [nakdimon.txt](native/nakdimon.txt) |
| libtashkeel<br>Arabic vowels. Its tables are in the app; its model is downloaded with the Arabic voices. https://github.com/mush42/libtashkeel | copy in Piper | MIT | [libtashkeel.txt](native/libtashkeel.txt) |
| xn-ptts<br>Its rules for numbers and symbols, which Phonon needs, were rewritten in Go. https://github.com/gradium-ai/xn-ptts | commit 1102157 | MIT or Apache-2.0 | [xn-ptts.txt](native/xn-ptts.txt) |
| Go<br>Runtime and standard library. https://go.dev | 1.26 | BSD-3-Clause | [go.txt](native/go.txt) |
| mingw-w64 and libgcc<br>Windows only. https://www.mingw-w64.org | of the compiler | ZPL-2.1 and others; GPL-3.0-or-later with exception | [mingw-w64.txt](native/mingw-w64.txt) |
| Microsoft Visual C++ runtime<br>Windows only | 14.40 or later | Microsoft, distributable | [microsoft-visual-cpp-runtime.txt](native/microsoft-visual-cpp-runtime.txt) |

## Word lists and voices

| Name | Version | Licence | Text |
|---|---|---|---|
| Pronunciation dictionaries<br>Made from misaki, Kitten TTS 2 and the CMU Pronouncing Dictionary. https://github.com/hexgrad/misaki | misaki commit fba1236595f2d2bf21d414ba6e57d25256afada3 | Apache-2.0 and BSD-2-Clause | [pronunciation-dictionaries.txt](data/pronunciation-dictionaries.txt) |
| Word list of the text check<br>Made from SCOWL and the CMU Pronouncing Dictionary. http://wordlist.aspell.net | SCOWL as packaged by Debian | Free for any use, see the text; BSD-2-Clause | [word-list-of-the-text-check.txt](data/word-list-of-the-text-check.txt) |
| Voices of Chatterbox Nano<br>Made from recordings of LibriVox and from the example of Resemble AI. https://huggingface.co/ResembleAI/chatterbox-nano | Voice-Zero, and chatterbox-nano commit 71ccd1d0081b430592cea481f4307e764e07bc64 | CC0-1.0 and MIT | [voices-of-chatterbox-nano.txt](data/voices-of-chatterbox-nano.txt) |

## Go modules

| Name | Version | Licence | Text |
|---|---|---|---|
| github.com/abadojack/whatlanggo | v1.0.1 | MIT | [github.com_abadojack_whatlanggo.txt](go/github.com_abadojack_whatlanggo.txt) |
| github.com/ebitengine/purego | v0.11.3 | Apache-2.0 | [github.com_ebitengine_purego.txt](go/github.com_ebitengine_purego.txt) |
| github.com/gen2brain/malgo | v0.11.28 | Unlicense | [github.com_gen2brain_malgo.txt](go/github.com_gen2brain_malgo.txt) |
| github.com/go-ole/go-ole | v1.3.0 | MIT | [github.com_go-ole_go-ole.txt](go/github.com_go-ole_go-ole.txt) |
| github.com/shirou/gopsutil/v4 | v4.26.11 | BSD-3-Clause | [github.com_shirou_gopsutil_v4.txt](go/github.com_shirou_gopsutil_v4.txt) |
| github.com/tklauser/go-sysconf | v0.4.0 | BSD-3-Clause | [github.com_tklauser_go-sysconf.txt](go/github.com_tklauser_go-sysconf.txt) |
| github.com/wailsapp/wails/v3 | v3.2.0 | MIT | [github.com_wailsapp_wails_v3.txt](go/github.com_wailsapp_wails_v3.txt) |
| github.com/yalue/onnxruntime_go | v1.32.1 | MIT | [github.com_yalue_onnxruntime_go.txt](go/github.com_yalue_onnxruntime_go.txt) |
| github.com/yuin/goldmark | v1.8.8 | MIT | [github.com_yuin_goldmark.txt](go/github.com_yuin_goldmark.txt) |
| github.com/yusufpapurcu/wmi | v1.2.4 | MIT | [github.com_yusufpapurcu_wmi.txt](go/github.com_yusufpapurcu_wmi.txt) |
| golang.org/x/mod | v0.43.0 | BSD-3-Clause | [golang.org_x_mod.txt](go/golang.org_x_mod.txt) |
| golang.org/x/sys | v0.51.0 | BSD-3-Clause | [golang.org_x_sys.txt](go/golang.org_x_sys.txt) |
| golang.org/x/term | v0.46.0 | BSD-3-Clause | [golang.org_x_term.txt](go/golang.org_x_term.txt) |
| golang.org/x/text | v0.45.0 | BSD-3-Clause | [golang.org_x_text.txt](go/golang.org_x_text.txt) |

## Interface

| Name | Version | Licence | Text |
|---|---|---|---|
| @codemirror/autocomplete | 6.20.4 | MIT | [codemirror_autocomplete.txt](web/codemirror_autocomplete.txt) |
| @codemirror/commands | 6.11.2 | MIT | [codemirror_commands.txt](web/codemirror_commands.txt) |
| @codemirror/language | 6.13.1 | MIT | [codemirror_language.txt](web/codemirror_language.txt) |
| @codemirror/lint | 6.9.8 | MIT | [codemirror_lint.txt](web/codemirror_lint.txt) |
| @codemirror/state | 6.7.6 | MIT | [codemirror_state.txt](web/codemirror_state.txt) |
| @codemirror/streamparser | 6.0.0 | MIT | [codemirror_streamparser.txt](web/codemirror_streamparser.txt) |
| @codemirror/view | 6.44.5 | MIT | [codemirror_view.txt](web/codemirror_view.txt) |
| @lezer/common | 1.5.7 | MIT | [lezer_common.txt](web/lezer_common.txt) |
| @lezer/highlight | 1.2.5 | MIT | [lezer_highlight.txt](web/lezer_highlight.txt) |
| @lezer/lr | 1.4.14 | MIT | [lezer_lr.txt](web/lezer_lr.txt) |
| @marijn/find-cluster-break | 1.0.4 | MIT | [marijn_find-cluster-break.txt](web/marijn_find-cluster-break.txt) |
| @popperjs/core | 2.11.8 | MIT | [popperjs_core.txt](web/popperjs_core.txt) |
| @wailsio/runtime | 3.2.0 | MIT | [wailsio_runtime.txt](web/wailsio_runtime.txt) |
| bootstrap | 5.3.9 | MIT | [bootstrap.txt](web/bootstrap.txt) |
| bootstrap-icons | 1.13.2 | MIT | [bootstrap-icons.txt](web/bootstrap-icons.txt) |
| crelt | 1.0.7 | MIT | [crelt.txt](web/crelt.txt) |
| esm-env | 1.2.2 | MIT | [esm-env.txt](web/esm-env.txt) |
| style-mod | 4.1.5 | MIT | [style-mod.txt](web/style-mod.txt) |
| svelte | 5.63.0 | MIT | [svelte.txt](web/svelte.txt) |
| w3c-keyname | 2.2.8 | MIT | [w3c-keyname.txt](web/w3c-keyname.txt) |

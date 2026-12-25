// Command licences collects the licence texts of all Go and JavaScript packages
// that are in the app, and writes the overview: licences/NOTICE.md for people who
// look at the files, and licences/parts.json for the app. Run it in the root of
// the repository after a dependency changed, with frontend/node_modules installed:
//
//	go run ./scripts/licences
//
// The texts of the native parts, in licences/native, are kept by hand.
package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/licences"
)

type part = licences.Part

// The versions are those in scripts/native.sh; a test in licences compares them.
var native = []part{
	{
		Name: "espeak-ng and its data", Version: "commit 724808c5a83f9ef95fdd0db886ba7ba537ff224a", Licence: "GPL-3.0-or-later",
		File: "native/espeak-ng.txt", Note: "Pronunciation. https://github.com/espeak-ng/espeak-ng",
	},
	{
		Name: "LAME", Version: "3.100", Licence: "LGPL-2.0-or-later",
		File: "native/lame.txt", Note: "MP3 encoder. https://lame.sourceforge.io",
	},
	{
		Name: "ONNX Runtime", Version: "1.28.3; on Apple silicon 1.28.2", Licence: "MIT",
		File: "native/onnxruntime.txt", Note: "Runs the voice models. https://onnxruntime.ai. The file for Apple silicon was built by the sherpa-onnx project (sherpa-onnx-go-macos v2.0.4), the one for Intel Macs by Teeter Totter.",
	},
	{
		Name: "dr_mp3", Version: "commit aec2dd20667f54acfdb66031217df6d240f56c52", Licence: "Public domain or MIT-0",
		File: "native/dr_mp3.txt", Note: "MP3 decoder, based on minimp3. https://github.com/mackron/dr_libs",
	},
	{
		Name: "miniaudio", Version: "0.11.26", Licence: "Public domain or MIT-0",
		File: "native/miniaudio.txt", Note: "Playback and recording, part of malgo. https://miniaud.io",
	},
	{
		Name: "Piper", Version: "commit d38c23a6bfcd8f35341a01f44136883a622402bd", Licence: "GPL-3.0-or-later",
		File: "native/piper.txt", Note: "Its text handling was rewritten in Go. https://github.com/OHF-Voice/piper1-gpl",
	},
	{
		Name: "Nakdimon", Version: "copy in Piper", Licence: "MIT",
		File: "native/nakdimon.txt", Note: "Hebrew vowels. Its tables are in the app; its model is downloaded with the Hebrew voice. https://github.com/elazarg/nakdimon",
	},
	{
		Name: "libtashkeel", Version: "copy in Piper", Licence: "MIT",
		File: "native/libtashkeel.txt", Note: "Arabic vowels. Its tables are in the app; its model is downloaded with the Arabic voices. https://github.com/mush42/libtashkeel",
	},
	{
		Name: "xn-ptts", Version: "commit 1102157", Licence: "MIT or Apache-2.0",
		File: "native/xn-ptts.txt", Note: "Its rules for numbers and symbols, which Phonon needs, were rewritten in Go. https://github.com/gradium-ai/xn-ptts",
	},
	{
		Name: "Go", Version: "1.26", Licence: "BSD-3-Clause",
		File: "native/go.txt", Note: "Runtime and standard library. https://go.dev",
	},
	{
		Name: "mingw-w64 and libgcc", Version: "of the compiler", Licence: "ZPL-2.1 and others; GPL-3.0-or-later with exception",
		File: "native/mingw-w64.txt", Note: "Windows only. https://www.mingw-w64.org",
	},
	{
		Name: "Microsoft Visual C++ runtime", Version: "14.40 or later", Licence: "Microsoft, distributable",
		File: "native/microsoft-visual-cpp-runtime.txt", Note: "Windows only",
	},
}

// Word lists and voices in the app. Here file is where the text is kept in the
// source.
var data = []part{
	{
		Name: "Pronunciation dictionaries", Version: "misaki commit fba1236595f2d2bf21d414ba6e57d25256afada3", Licence: "Apache-2.0 and BSD-2-Clause",
		File: "internal/engines/enginekit/misaki/data/LICENCE.txt", Note: "Made from misaki, Kitten TTS 2 and the CMU Pronouncing Dictionary. https://github.com/hexgrad/misaki",
	},
	{
		Name: "Word list of the text check", Version: "SCOWL as packaged by Debian", Licence: "Free for any use, see the text; BSD-2-Clause",
		File: "internal/text/data/LICENCE.txt", Note: "Made from SCOWL and the CMU Pronouncing Dictionary. http://wordlist.aspell.net",
	},
	{
		Name: "Voices of Chatterbox Nano", Version: "Voice-Zero, and chatterbox-nano commit 71ccd1d0081b430592cea481f4307e764e07bc64", Licence: "CC0-1.0 and MIT",
		File: "internal/engines/chatterbox/voices/LICENCE.txt", Note: "Made from recordings of LibriVox and from the example of Resemble AI. https://huggingface.co/ResembleAI/chatterbox-nano",
	},
}

// Packages of frontend/package.json that only build or test the interface.
var webTools = []string{
	"@axe-core/playwright", "@playwright/test", "@sveltejs/vite-plugin-svelte", "@types/node",
	"sass", "svelte-check", "typescript", "vite", "vitest",
}

// The interface half of Wails comes without its licence; the Go half has it.
const (
	wailsWeb = "@wailsio/runtime"
	wailsGo  = "github.com/wailsapp/wails/v3"
)

func main() {
	log.SetFlags(0)
	if err := run(); err != nil {
		log.Fatal("licences: ", err)
	}
}

func run() error {
	goParts, err := goModules()
	if err != nil {
		return err
	}
	webParts, err := webPackages()
	if err != nil {
		return err
	}
	dataParts, err := dataTexts()
	if err != nil {
		return err
	}
	groups := []licences.Group{
		{Title: "Native parts", Parts: native},
		{Title: "Word lists and voices", Parts: dataParts},
		{Title: "Go modules", Parts: goParts},
		{Title: "Interface", Parts: webParts},
	}
	list, err := json.MarshalIndent(groups, "", "  ")
	if err != nil {
		return err
	}
	return errors.Join(
		os.WriteFile("licences/parts.json", append(list, '\n'), 0o644),
		os.WriteFile("licences/NOTICE.md", notice(groups), 0o644),
	)
}

func notice(groups []licences.Group) []byte {
	var b bytes.Buffer
	b.WriteString(`# Notices

Teeter Totter is free software under the GNU General Public License, version 3
(see LICENSE). It contains the work of others, listed here. The full licence
texts are in this folder.

Models, and the voices that are downloaded, are not part of the app. Each has its
own licence, which the app shows before the download.

The source code of espeak-ng and LAME, and the script that builds them, are
published with every release of Teeter Totter.
`)
	for _, g := range groups {
		table(&b, g.Title, g.Parts)
	}
	return b.Bytes()
}

func table(b *bytes.Buffer, title string, parts []part) {
	fmt.Fprintf(b, "\n## %s\n\n| Name | Version | Licence | Text |\n|---|---|---|---|\n", title)
	for _, p := range parts {
		name := p.Name
		if p.Note != "" {
			name += "<br>" + p.Note
		}
		fmt.Fprintf(b, "| %s | %s | %s | [%s](%s) |\n", name, p.Version, p.Licence, filepath.Base(p.File), p.File)
	}
}

// dataTexts copies the texts of the word lists and voices into licences/data.
func dataTexts() ([]part, error) {
	if err := emptyFolder("licences/data"); err != nil {
		return nil, err
	}
	parts := slices.Clone(data)
	for i, p := range parts {
		text, err := os.ReadFile(p.File)
		if err != nil {
			return nil, err
		}
		parts[i].File = "data/" + strings.ReplaceAll(strings.ToLower(p.Name), " ", "-") + ".txt"
		if err := os.WriteFile("licences/"+parts[i].File, text, 0o644); err != nil {
			return nil, err
		}
	}
	return parts, nil
}

func emptyFolder(dir string) error {
	if err := os.RemoveAll(dir); err != nil {
		return err
	}
	return os.MkdirAll(dir, 0o755)
}

// ---------- Go ----------

func goModules() ([]part, error) {
	type module struct {
		Path, Version, Dir string
		Main               bool
		Replace            *module
	}
	found := map[string]module{}
	for _, target := range []string{"windows/amd64", "darwin/arm64", "darwin/amd64"} {
		goos, goarch, _ := strings.Cut(target, "/")
		cmd := exec.Command("go", "list", "-deps", "-json=Module", "./...")
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+goarch, "CGO_ENABLED=1")
		cmd.Stderr = os.Stderr
		out, err := cmd.Output()
		if err != nil {
			return nil, fmt.Errorf("go list for %s: %w", target, err)
		}
		for dec := json.NewDecoder(bytes.NewReader(out)); ; {
			var pkg struct{ Module *module }
			if err := dec.Decode(&pkg); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				return nil, err
			}
			if m := pkg.Module; m != nil && !m.Main {
				if m.Replace != nil {
					m = m.Replace
				}
				found[m.Path] = *m
			}
		}
	}
	var parts []part
	for _, m := range found {
		parts = append(parts, part{Name: m.Path, Version: m.Version, File: m.Dir})
	}
	return collect("go", parts)
}

// ---------- JavaScript ----------

// webPackages follows the dependencies that npm installed.
func webPackages() ([]part, error) {
	var manifest struct{ Dependencies, DevDependencies map[string]string }
	if err := readJSON("frontend/package.json", &manifest); err != nil {
		return nil, err
	}
	type entry struct {
		Version                        string
		Dependencies, PeerDependencies map[string]string
	}
	var lock struct{ Packages map[string]entry }
	if err := readJSON("frontend/package-lock.json", &lock); err != nil {
		return nil, err
	}
	var parts []part
	seen := map[string]bool{}
	var follow func(map[string]string)
	follow = func(names map[string]string) {
		for name := range names {
			e, installed := lock.Packages["node_modules/"+name]
			if !installed || seen[name] || strings.HasPrefix(name, "@types/") || slices.Contains(webTools, name) {
				continue // not installed: an optional peer
			}
			seen[name] = true
			if name == "svelte" { // its other dependencies belong to the compiler
				e.Dependencies = map[string]string{"esm-env": ""}
			}
			parts = append(parts, part{Name: name, Version: e.Version, File: filepath.Join("frontend/node_modules", filepath.FromSlash(name))})
			follow(e.Dependencies)
			follow(e.PeerDependencies)
		}
	}
	follow(manifest.Dependencies)
	follow(manifest.DevDependencies)
	for i := range parts {
		if parts[i].Name == wailsWeb {
			dir, err := exec.Command("go", "list", "-m", "-f", "{{.Dir}}", wailsGo).Output()
			if err != nil {
				return nil, fmt.Errorf("finding %s: %w", wailsGo, err)
			}
			parts[i].File = strings.TrimSpace(string(dir))
		}
	}
	return collect("web", parts)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, v); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	return nil
}

// ---------- texts ----------

var licenceFile = regexp.MustCompile(`(?i)^(un)?licen[sc]e|^copying|^notice|^patents$`)

// collect replaces licences/<dir> by the texts of the parts. On entry, file is
// the folder of each part; in the result it is the text, and licence is set.
func collect(dir string, parts []part) ([]part, error) {
	slices.SortFunc(parts, func(a, b part) int { return cmp.Compare(a.Name, b.Name) })
	out := filepath.Join("licences", dir)
	if err := emptyFolder(out); err != nil {
		return nil, err
	}
	for i, p := range parts {
		text, err := licenceText(p.File)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", p.Name, err)
		}
		if parts[i].Licence, err = identify(text); err != nil {
			return nil, fmt.Errorf("%s: %w", p.Name, err)
		}
		name := strings.NewReplacer("/", "_", "@", "").Replace(p.Name) + ".txt"
		parts[i].File = dir + "/" + name
		if err := os.WriteFile(filepath.Join(out, name), []byte(text), 0o644); err != nil {
			return nil, err
		}
	}
	return parts, nil
}

func licenceText(dir string) (string, error) {
	files, err := os.ReadDir(dir)
	if err != nil {
		return "", err
	}
	var texts []string
	for _, f := range files {
		if f.IsDir() || !licenceFile.MatchString(f.Name()) {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err != nil {
			return "", err
		}
		texts = append(texts, strings.TrimSpace(strings.ReplaceAll(string(b), "\r\n", "\n"))+"\n")
	}
	if len(texts) == 0 {
		return "", errors.New("no licence file; look for one and handle it here")
	}
	return strings.Join(texts, "\n\n"), nil
}

// identify names the licence. An unknown one stops the program on purpose:
// somebody has to check that it fits the GPL.
func identify(text string) (string, error) {
	words := strings.Join(strings.Fields(text), " ")
	for _, l := range []struct{ name, phrase string }{
		{"Apache-2.0", "Apache License Version 2.0"},
		{"MPL-2.0", "Mozilla Public License Version 2.0"},
		{"Unlicense", "This is free and unencumbered software released into the public domain"},
		{"MIT", "Permission is hereby granted, free of charge, to any person obtaining a copy"},
		{"BSD-3-Clause", "to endorse or promote products derived from"},
		{"BSD-2-Clause", "Redistributions in binary form must reproduce"},
		{"ISC", "Permission to use, copy, modify, and/or distribute this software for any purpose"},
	} {
		if strings.Contains(words, l.phrase) {
			return l.name, nil
		}
	}
	return "", fmt.Errorf("unknown licence: %.200s", words)
}

package catalog

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

// maxProblems keeps the message readable when a file is wrong throughout.
const maxProblems = 8

var (
	modelID  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
	partID   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`) // voices, variants, controls, tags, sources
	langCode = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
	repoName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*/[A-Za-z0-9][A-Za-z0-9._-]*$`)
	commitID = regexp.MustCompile(`^[0-9a-f]{40}$`)
	sha256ID = regexp.MustCompile(`^[0-9a-f]{64}$`)
	segment  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._+-]*$`)
	asset    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]*$`)
)

// features are the words that sysinfo has for what a processor can do.
var features = []string{"AVX", "AVX2", "AVX512", "VNNI", "DOTPROD"}

// checker collects problems, each naming the place in the file.
type checker struct {
	spec     *core.ModelSpec
	problems []error
}

func (c *checker) add(format string, a ...any) {
	c.problems = append(c.problems, fmt.Errorf(format, a...))
}

func (c *checker) want(ok bool, format string, a ...any) {
	if !ok {
		c.add(format, a...)
	}
}

// Validate checks a model description and explains everything that is wrong.
func Validate(spec *core.ModelSpec) error {
	c := &checker{spec: spec}
	c.basics()
	c.languages()
	c.variants()
	c.controls()
	c.tags()
	c.voices()
	c.sources()
	c.files()
	if extra := len(c.problems) - maxProblems; extra > 0 {
		c.problems = append(c.problems[:maxProblems], fmt.Errorf("and %d more problems", extra))
	}
	return errors.Join(c.problems...)
}

func (c *checker) basics() {
	s := c.spec
	c.want(modelID.MatchString(s.ID) && !store.IsReservedName(s.ID), "id %q: use small letters, digits and hyphens", s.ID)
	c.want(s.Name != "", "name is missing")
	c.want(s.Engine != "", "engine is missing")
	c.want(s.Licence.Name != "", "licence.name is missing")
	c.optionalURL("licence.url", s.Licence.URL)
	c.optionalURL("homepage", s.Homepage)
	c.want(s.Threads >= 0, "threads is below 0")
	c.want(plausibleRate(s.SampleRate), "sampleRate %d: use a value from 8000 to 96000", s.SampleRate)
	c.want(s.Chunk.Target > 0 && s.Chunk.Max >= s.Chunk.Target, "chunk: target must be above 0 and max at least as large")
	c.want(s.Chunk.Gap >= 0 && s.Chunk.Gap <= 5, "chunk.gap %v: use 0 to 5 seconds", s.Chunk.Gap)
}

func plausibleRate(r int) bool { return r >= 8000 && r <= 96000 }

func (c *checker) optionalURL(where, address string) {
	if address != "" {
		c.url(where, address)
	}
}

func (c *checker) url(where, address string) {
	c.want(isHTTPS(address), "%s %q: only https addresses are allowed", where, address)
}

func isHTTPS(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Scheme == "https" && u.Host != "" && u.User == nil
}

// unique checks the ids of a list: well formed, and each used once.
func unique[T any](c *checker, list string, items []T, id func(T) string, form *regexp.Regexp) {
	seen := map[string]bool{}
	for i, it := range items {
		v := id(it)
		c.want(form.MatchString(v), "%s[%d]: %q is not a usable id", list, i, v)
		c.want(!seen[v], "%s: %q is listed twice", list, v)
		seen[v] = true
	}
}

func (c *checker) languages() {
	s := c.spec
	c.want(len(s.Languages) > 0, "languages: at least one is needed")
	unique(c, "languages", s.Languages, func(l core.Language) string { return l.Code }, langCode)
	for _, l := range s.Languages {
		c.want(l.Name != "", "language %q has no name", l.Code)
		c.want(l.ChunkMax >= 0 && l.ChunkMax <= s.Chunk.Max, "language %q: chunkMax must not be above chunk.max", l.Code)
		first := s.Voice(l.Voice)
		c.want(l.Voice == "" || first != nil && first.Speaks(l.Code), "language %q: the voice %q does not speak it", l.Code, l.Voice)
	}
	c.want(s.Language(s.DefaultLanguage) != nil, "defaultLanguage %q is not in languages", s.DefaultLanguage)
}

func (c *checker) variants() {
	s := c.spec
	c.want(len(s.Variants) > 0, "variants: at least one is needed")
	unique(c, "variants", s.Variants, func(v core.Variant) string { return v.ID }, partID)
	recommended := 0
	for _, v := range s.Variants {
		c.want(v.Label != "", "variant %q has no label", v.ID)
		c.want(v.PeakMemoryMB > 0, "variant %q: peakMemoryMB is missing", v.ID)
		c.want(v.RTF >= 0, "variant %q: rtf is below 0", v.ID)
		c.known(fmt.Sprintf("variant %q", v.ID), "language", v.Languages, func(id string) bool { return s.Language(id) != nil })
		c.known(fmt.Sprintf("variant %q: needs", v.ID), "processor feature", v.Needs, func(id string) bool { return slices.Contains(features, id) })
		c.defaults(fmt.Sprintf("variant %q", v.ID), v.Defaults)
		if v.Recommended {
			recommended++
		}
	}
	c.want(recommended <= 1, "variants: only one can be recommended")
	for _, l := range s.Languages {
		c.want(slices.ContainsFunc(s.Variants, func(v core.Variant) bool { return v.Speaks(l.Code) }), "language %q has no variant", l.Code)
	}
}

func (c *checker) controls() {
	unique(c, "controls", c.spec.Controls, func(x core.Control) string { return x.ID }, partID)
	for _, x := range c.spec.Controls {
		c.want(x.Label != "", "control %q has no label", x.ID)
		c.want(x.Shared == "" || x.Shared == "speed" && x.Type == "range", "control %q: shared can only be \"speed\", on a range", x.ID)
		switch x.Type {
		case "range":
			c.want(x.Min < x.Max, "control %q: min must be below max", x.ID)
			c.want(x.Step > 0 && x.Step <= x.Max-x.Min, "control %q: step does not fit the range", x.ID)
		case "toggle":
		case "select":
			c.want(len(x.Options) > 0, "control %q has no options", x.ID)
			for i, o := range x.Options {
				first := slices.IndexFunc(x.Options, func(p core.Option) bool { return p.Value == o.Value })
				c.want(first == i, "control %q: the option %v is listed twice", x.ID, o.Value)
			}
		default:
			c.add("control %q: type %q must be range, toggle or select", x.ID, x.Type)
			continue
		}
		c.want(allowed(&x, x.Default), "control %q: default %v is not a possible value", x.ID, x.Default)
	}
}

// allowed reports whether a control can have a value.
func allowed(x *core.Control, v float64) bool {
	switch x.Type {
	case "range":
		return v >= x.Min && v <= x.Max
	case "toggle":
		return v == 0 || v == 1
	}
	return slices.ContainsFunc(x.Options, func(o core.Option) bool { return o.Value == v })
}

func (c *checker) tags() {
	unique(c, "tags", c.spec.Tags, func(t core.Tag) string { return t.ID }, partID)
	for _, t := range c.spec.Tags {
		c.want(t.Text != "", "tag %q has no text", t.ID)
		c.want(t.Label != "", "tag %q has no label", t.ID)
	}
}

func (c *checker) voices() {
	s := c.spec
	needed := slices.ContainsFunc(s.Variants, func(v core.Variant) bool { return !s.DesignsVoice(v.ID) })
	c.want(len(s.Voices) > 0 || s.Capabilities.Cloning || !needed, "voices: at least one is needed, because the model cannot clone or design voices")
	unique(c, "voices", s.Voices, func(v core.Voice) string { return v.ID }, partID)
	defaults := map[string]string{}
	for i := range s.Voices {
		v := &s.Voices[i]
		where := fmt.Sprintf("voice %q", v.ID)
		c.want(v.Name != "", "%s has no name", where)
		c.want(slices.Contains([]string{"", "female", "male"}, v.Gender), "%s: gender %q must be female, male or empty", where, v.Gender)
		c.want(v.SampleRate == 0 || plausibleRate(v.SampleRate), "%s: sampleRate %d", where, v.SampleRate)
		c.want(v.RTF >= 0 && v.PeakMemoryMB >= 0, "%s: rtf and peakMemoryMB cannot be below 0", where)
		c.optionalURL(where+": licenceUrl", v.LicenceURL)
		c.optionalURL(where+": sampleUrl", v.SampleURL)
		c.known(where, "language", v.Languages, func(id string) bool { return s.Language(id) != nil })
		c.voiceSettings(where, v)
		if !v.Default {
			continue
		}
		for _, l := range s.Languages {
			if v.Speaks(l.Code) {
				c.want(defaults[l.Code] == "", "%s: %q is already the default voice for %s", where, defaults[l.Code], l.Code)
				defaults[l.Code] = v.ID
			}
		}
	}
}

func (c *checker) voiceSettings(where string, v *core.Voice) {
	c.defaults(where, v.Defaults)
	seen := map[int]bool{}
	for _, sp := range v.Speakers {
		c.want(sp.ID >= 0 && !seen[sp.ID], "%s: speaker %d is below 0 or listed twice", where, sp.ID)
		seen[sp.ID] = true
	}
}

func (c *checker) defaults(where string, values map[string]float64) {
	for id, value := range values {
		x := c.spec.Control(id)
		c.want(x != nil, "%s: defaults name the control %q, which does not exist", where, id)
		c.want(x == nil || allowed(x, value), "%s: default %v is not possible for %q", where, value, id)
	}
}

// known checks references to other parts of the file.
func (c *checker) known(where, kind string, ids []string, exists func(string) bool) {
	for _, id := range ids {
		c.want(exists(id), "%s: there is no %s %q", where, kind, id)
	}
}

func (c *checker) sources() {
	for key, src := range c.spec.Sources {
		c.want(partID.MatchString(key), "sources: %q is not a usable id", key)
		c.want(repoName.MatchString(src.Repo), "source %q: repo %q must look like owner/name", key, src.Repo)
		c.want(commitID.MatchString(src.Revision), "source %q: revision must be a full commit id of 40 characters, not a branch", key)
	}
}

func (c *checker) files() {
	s := c.spec
	c.want(len(s.Files) > 0, "files: at least one is needed")
	paths := map[string]bool{}
	for i := range s.Files {
		f := &s.Files[i]
		where := fmt.Sprintf("file %q", f.Path)
		c.want(isSafePath(f.Path), "%s: use a relative path with plain letters, digits, dots, hyphens and slashes", where)
		key := strings.ToLower(f.Path) // Windows and macOS ignore case
		c.want(!paths[key], "%s is listed twice", where)
		paths[key] = true
		c.want(f.Bytes > 0, "%s: bytes is missing", where)
		c.want(sha256ID.MatchString(f.SHA256), "%s: sha256 must be 64 small hexadecimal characters", where)
		c.origins(where, f)
		c.known(where, "variant", f.Variants, func(id string) bool { return s.Variant(id) != nil })
		c.known(where, "language", f.Languages, func(id string) bool { return s.Language(id) != nil })
		c.known(where, "voice", f.Voices, func(id string) bool { return s.Voice(id) != nil })
		c.want(!f.Cloning || s.Capabilities.Cloning, "%s is for cloning, which the model cannot do", where)
	}
	for i := range s.Files {
		for dir := path.Dir(strings.ToLower(s.Files[i].Path)); dir != "." && dir != "/"; dir = path.Dir(dir) {
			c.want(!paths[dir], "file %q: %q cannot be both a file and a folder", s.Files[i].Path, dir)
		}
	}
}

func (c *checker) origins(where string, f *core.File) {
	c.want(f.Source != "" || f.Mirror != "" || len(f.URLs) > 0, "%s has no download address", where)
	if f.Source != "" {
		_, ok := c.spec.Sources[f.Source]
		c.want(ok, "%s: there is no source %q", where, f.Source)
	}
	c.want(f.Remote == "" || isRemotePath(f.Remote), "%s: remote %q is not a path inside the repository", where, f.Remote)
	c.want(f.Mirror == "" || asset.MatchString(f.Mirror), "%s: mirror %q is not a usable file name", where, f.Mirror)
	for _, u := range f.URLs {
		c.url(where, u)
	}
}

// isSafePath accepts relative paths that mean the same on every system and
// cannot leave their folder.
func isSafePath(p string) bool {
	if len(p) > 150 {
		return false
	}
	for part := range strings.SplitSeq(p, "/") {
		if !segment.MatchString(part) || strings.HasSuffix(part, ".") || strings.HasSuffix(part, store.PartSuffix) || store.IsReservedName(part) {
			return false
		}
	}
	return true
}

// isRemotePath is more relaxed: the name is only used in a web address.
func isRemotePath(p string) bool {
	for part := range strings.SplitSeq(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

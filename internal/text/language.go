package text

import "strings"

// language is a BCP 47 code split into the parts this package needs.
type language struct {
	code string // lower case, "en-us"
	base string // "en"
}

func newLanguage(code string) language {
	code = strings.ToLower(strings.ReplaceAll(code, "_", "-"))
	base, _, _ := strings.Cut(code, "-")
	switch base {
	case "cmn", "yue":
		base = "zh"
	case "nb", "nn":
		base = "no"
	case "arb":
		base = "ar"
	case "und": // the model reads any language, or several
		base = ""
	}
	return language{code: code, base: base}
}

func (l language) english() bool { return l.base == "en" }

// american reports whether dates are written month first.
func (l language) american() bool {
	switch l.code {
	case "en", "en-us", "en-ph", "en-ca":
		return true
	}
	return false
}

// fits reports whether something meant for the language filter applies here:
// "en" fits "en-US", but "en-GB" does not.
func (l language) fits(filter string) bool {
	if filter == "" {
		return true
	}
	f := newLanguage(filter)
	return f.code == l.code || (f.code == f.base && f.base == l.base) || (l.code == l.base && f.base == l.base)
}

// fullStop ends a line that has no punctuation of its own.
func (l language) fullStop() string {
	switch l.base {
	case "zh", "ja":
		return "。"
	case "hi", "ne", "mr", "bn", "sa":
		return "।"
	case "ur":
		return "۔"
	}
	return "."
}

// comma ends a piece that was cut in the middle of a sentence.
func (l language) comma() string {
	switch l.base {
	case "zh":
		return "，"
	case "ja":
		return "、"
	case "ar", "fa", "ur":
		return "،"
	}
	return ","
}

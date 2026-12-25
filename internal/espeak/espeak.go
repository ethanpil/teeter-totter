// Package espeak turns text into IPA with a statically linked espeak-ng, one
// clause at a time, exactly the way piper1-gpl does.
//
// espeak-ng keeps its state in C globals, so one mutex guards every call and the
// package offers functions instead of instances. It is safe for concurrent use.
package espeak

/*
#include <stdlib.h>
#include <string.h>
#include <espeak-ng/speak_lib.h>

typedef struct { const char *pos; } tt_cursor;

static int tt_init(const char *dir) {
	return espeak_Initialize(AUDIO_OUTPUT_SYNCHRONOUS, 0, dir, espeakINITIALIZE_DONT_EXIT);
}
// Returns the next clause (a static buffer, valid until the next call).
static const char *tt_next(tt_cursor *c, int mode, int *term) {
	const void *p = c->pos;
	const char *r = espeak_TextToPhonemesWithTerminator(&p, espeakCHARS_UTF8, mode, term);
	c->pos = p;
	return r;
}
static const espeak_VOICE *tt_voice_at(const espeak_VOICE **v, int i) { return v[i]; }
*/
import "C"

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/text/unicode/norm"

	"github.com/ethanpil/teeter-totter/internal/bundle"
)

// DataName is the folder that Init needs, as it ships with the app.
const DataName = "espeak-ng-data"

var (
	mu      sync.Mutex
	dataDir string            // non-empty once initialised
	aliases map[string]string // lower-case language code -> espeak voice name
	usable  map[string]bool   // voices whose dictionary was found
)

// ErrNotInitialized is returned when Init has not succeeded yet.
var ErrNotInitialized = errors.New("espeak: Init has not been called")

// Terminator is espeak-ng's CLAUSE_* bit field, already masked with 0xFFFFF.
type Terminator uint32

const (
	typeClause   = 0x00040000
	typeSentence = 0x00080000
	mask         = 0x000FFFFF

	Period      Terminator = 40 | 0x0000 | typeSentence
	Question    Terminator = 40 | 0x2000 | typeSentence
	Exclamation Terminator = 45 | 0x3000 | typeSentence
	Comma       Terminator = 20 | 0x1000 | typeClause
	Colon       Terminator = 30 | 0x0000 | typeClause
	Semicolon   Terminator = 30 | 0x1000 | typeClause
)

// Mark returns the punctuation Piper appends for this terminator: one of
// . ? ! , : ; or "" (end of text without punctuation, paragraph break, dash...).
func (t Terminator) Mark() string {
	switch t {
	case Period:
		return "."
	case Question:
		return "?"
	case Exclamation:
		return "!"
	case Comma:
		return ","
	case Colon:
		return ":"
	case Semicolon:
		return ";"
	}
	return ""
}

// EndsSentence reports whether the clause closes a sentence.
func (t Terminator) EndsSentence() bool { return t&typeSentence != 0 }

// Clause is one espeak-ng clause.
type Clause struct {
	IPA        string // raw espeak-ng output, may contain "(en)" language flags
	Terminator Terminator
}

// Options changes the raw output. The zero value is what Piper uses.
type Options struct {
	Separator rune // put between phonemes, e.g. '_' (ignored when Tie is set)
	Tie       rune // put inside multi-letter phonemes, e.g. '^' or U+0361
}

func (o Options) mode() C.int {
	m := C.int(C.espeakPHONEMES_IPA)
	if o.Tie != 0 {
		return m | C.espeakPHONEMES_TIE | C.int(o.Tie)<<8
	}
	return m | C.int(o.Separator)<<8
}

// Init loads the data. dir is the espeak-ng-data folder itself; "" means the one
// that ships with the app. Calling it again with the same folder does nothing; a
// different folder reloads.
func Init(dir string) error {
	mu.Lock()
	defer mu.Unlock()
	if dir == "" {
		found, err := bundle.Data(DataName)
		if err != nil {
			return fmt.Errorf("espeak: %w", err)
		}
		dir = found
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if abs == dataDir {
		return nil
	}
	// espeak-ng silently tries other places (ESPEAK_DATA_PATH, HOME, the registry)
	// when the folder is wrong, so check first.
	for _, f := range []string{"phontab", "phonindex", "phondata", "intonations", "lang"} {
		if _, err := os.Stat(filepath.Join(abs, f)); err != nil {
			return fmt.Errorf("espeak: incomplete data folder: %w", err)
		}
	}
	if len(abs) > 4000 {
		return errors.New("espeak: the path of the data folder is too long")
	}
	if dataDir != "" {
		C.espeak_Terminate()
		dataDir, aliases, usable = "", nil, nil
	}
	c := C.CString(abs)
	defer C.free(unsafe.Pointer(c))
	if C.tt_init(c) <= 0 {
		return errors.New("espeak: initialisation failed")
	}
	var used *C.char
	C.espeak_Info(&used)
	if got := C.GoString(used); got != abs {
		C.espeak_Terminate()
		return fmt.Errorf("espeak: loaded data from %q instead of %q", got, abs)
	}
	dataDir, usable = abs, map[string]bool{}
	return nil
}

// Version returns the espeak-ng version string.
func Version() string {
	mu.Lock()
	defer mu.Unlock()
	return C.GoString(C.espeak_Info(nil))
}

// Voice describes one installed espeak-ng language.
type Voice struct {
	Codes []string // e.g. ["en-us", "en"]
	Name  string
	File  string // e.g. "gmw/en-US"; its last part is what espeak-ng itself accepts
}

// Voices lists the installed languages (one entry per language file).
func Voices() ([]Voice, error) {
	mu.Lock()
	defer mu.Unlock()
	if dataDir == "" {
		return nil, ErrNotInitialized
	}
	return voices(), nil
}

func voices() []Voice {
	list := C.espeak_ListVoices(nil)
	var out []Voice
	for i := 0; ; i++ {
		v := C.tt_voice_at(list, C.int(i))
		if v == nil {
			return out
		}
		o := Voice{Name: C.GoString(v.name), File: strings.ReplaceAll(C.GoString(v.identifier), "\\", "/")}
		// languages is a list of (priority byte, NUL-terminated code), ended by a zero byte
		for p := unsafe.Pointer(v.languages); *(*C.char)(p) != 0; {
			code := C.GoString((*C.char)(unsafe.Add(p, 1)))
			o.Codes = append(o.Codes, code)
			p = unsafe.Add(p, len(code)+2)
		}
		out = append(out, o)
	}
}

// setVoice accepts what espeak-ng accepts (its file name such as "en-us") and
// also any language code a voice file declares, such as "fr-fr" for "fr", which
// espeak_SetVoiceByName alone rejects.
func setVoice(name string) error {
	try := func(n string) bool {
		c := C.CString(n)
		defer C.free(unsafe.Pointer(c))
		return C.espeak_SetVoiceByName(c) == C.EE_OK
	}
	if try(name) {
		return nil
	}
	if aliases == nil {
		aliases = voiceAliases()
	}
	if f, ok := aliases[strings.ToLower(name)]; ok && try(f) {
		return nil
	}
	return fmt.Errorf("espeak: voice %q not found", name)
}

func voiceAliases() map[string]string {
	m := map[string]string{}
	for _, v := range voices() {
		for _, code := range v.Codes {
			code = strings.ToLower(code)
			if _, dup := m[code]; !dup {
				m[code] = path.Base(v.File)
			}
		}
	}
	return m
}

// Phonemize returns the clauses of text spoken by voice (e.g. "en-us").
func Phonemize(voice, text string, opt Options) ([]Clause, error) {
	mu.Lock()
	defer mu.Unlock()
	if dataDir == "" {
		return nil, ErrNotInitialized
	}
	if len(voice) == 0 || len(voice) > 39 || strings.ContainsAny(voice, "\x00/\\+") {
		return nil, fmt.Errorf("espeak: bad voice name %q", voice)
	}
	if err := setVoice(voice); err != nil {
		return nil, err
	}
	if !usable[voice] {
		if err := checkDictionary(C.GoString(C.espeak_GetCurrentVoice().identifier)); err != nil {
			return nil, err
		}
		usable[voice] = true
	}
	text = strings.ToValidUTF8(strings.ReplaceAll(text, "\x00", " "), " ")
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	ct := C.CString(text)
	defer C.free(unsafe.Pointer(ct))
	// The cursor lives in C memory: C stores a pointer in it.
	cur := (*C.tt_cursor)(C.malloc(C.size_t(unsafe.Sizeof(C.tt_cursor{}))))
	defer C.free(unsafe.Pointer(cur))
	cur.pos = ct
	var out []Clause
	mode := opt.mode()
	for cur.pos != nil {
		var term C.int
		r := C.tt_next(cur, mode, &term)
		if r == nil {
			return nil, errors.New("espeak: could not decode text")
		}
		out = append(out, Clause{C.GoString(r), Terminator(uint32(term) & mask)})
	}
	return out, nil
}

// checkDictionary reports a voice whose dictionary is not installed. espeak-ng
// itself only prints a line on stderr and then returns nonsense. Upstream's own
// data lacks four of them (fo, kaa, ps, xex).
func checkDictionary(file string) error {
	b, err := os.ReadFile(filepath.Join(dataDir, "lang", strings.ReplaceAll(file, "\\", "/")))
	if err != nil {
		return fmt.Errorf("espeak: %w", err)
	}
	dict := ""
	for line := range strings.Lines(string(b)) {
		f := strings.Fields(line)
		if len(f) < 2 {
			continue
		}
		if f[0] == "language" && dict == "" {
			dict, _, _ = strings.Cut(f[1], "-")
		} else if f[0] == "dictionary" {
			dict = f[1]
			break
		}
	}
	if _, err := os.Stat(filepath.Join(dataDir, dict+"_dict")); err != nil {
		return fmt.Errorf("espeak: no dictionary for this language: %w", err)
	}
	return nil
}

var langFlag = regexp.MustCompile(`\([^)]+\)`)

// StripLanguageFlags removes "(en)"-style markers that espeak-ng inserts around
// words it read with another language's rules.
func StripLanguageFlags(ipa string) string { return langFlag.ReplaceAllString(ipa, "") }

// Sentences joins clauses the way piper1-gpl's EspeakPhonemizer does: language
// flags removed, the punctuation mark kept, a space after a clause that does
// not end the sentence, and everything NFD-decomposed. For Piper, the phonemes
// are the runes of each string.
func Sentences(clauses []Clause) []string {
	var out []string
	var b strings.Builder
	for _, c := range clauses {
		b.WriteString(StripLanguageFlags(c.IPA))
		b.WriteString(c.Terminator.Mark())
		if c.Terminator.EndsSentence() {
			out = append(out, norm.NFD.String(b.String()))
			b.Reset()
		} else {
			b.WriteByte(' ')
		}
	}
	if b.Len() > 0 {
		out = append(out, norm.NFD.String(b.String()))
	}
	return out
}

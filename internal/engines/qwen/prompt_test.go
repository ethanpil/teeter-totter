package qwen

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
)

type promptCase struct {
	Text, Speaker, Language, Instruct string
	InstructIDs                       []int64   `json:"instruct_ids"`
	TextIDs                           []int64   `json:"text_ids"`
	Hints                             []int64   `json:"codec_prefix_ids"`
	RowLength                         []float64 `json:"row_l2"`
	First                             []float32 `json:"row0_first4"`
	Last                              []float32 `json:"last_first4"`
}

func (c promptCase) input() core.Input {
	code := map[string]string{"english": "en", "auto": "und"}[c.Language]
	if code == "" {
		code = c.Language
	}
	return core.Input{Spans: []core.Span{{Text: c.Text}}, Voice: c.Speaker, Language: code, Instruction: c.Instruct}
}

func (c promptCase) prompt(t *testing.T, tok tokenizer) prompt {
	t.Helper()
	e := &engine{options: core.LoadOptions{Spec: enginetest.Spec(t, "qwen")}, designs: c.Speaker == "", tokenizer: tok}
	p, err := e.newPrompt(c.input(), tok.read(c.Text, true))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPrompts(t *testing.T) {
	tok := testTokenizer(t)
	for _, c := range readJSON[[]promptCase](t, "testdata/prompts.json") {
		var want []position
		for _, id := range append(slices.Clone(c.InstructIDs), messageStart, assistant, newline) {
			want = append(want, position{id, nothing})
		}
		last := len(c.Hints) - 1
		for _, id := range c.Hints[:last] {
			want = append(want, position{textPad, id})
		}
		want = append(want, position{textStart, c.Hints[last]})
		for _, id := range c.TextIDs {
			want = append(want, position{id, speechPad})
		}
		want = append(want, position{textEnd, speechPad}, position{textPad, speechStart})
		if got := c.prompt(t, tok).positions(); !slices.Equal(got, want) {
			t.Errorf("%s %s %q: got %v, want %v", c.Speaker, c.Language, c.Instruct, got, want)
		}
	}
}

func TestDialects(t *testing.T) {
	tok := testTokenizer(t)
	for _, c := range []struct {
		voice, language string
		want            int64
	}{
		{"dylan", "zh", beijingDialect}, {"eric", "zh", sichuanDialect}, {"eric", "und", sichuanDialect}, {"dylan", "en", 2050},
		{"vivian", "zh", 2055}, {"vivian", "und", 0},
	} {
		if got := (promptCase{Text: "Hello world.", Speaker: c.voice, Language: c.language}).prompt(t, tok).language; got != c.want {
			t.Errorf("%s, %s: got %d, want %d", c.voice, c.language, got, c.want)
		}
	}
}

// TestCatalog keeps the lists in the catalog and here the same.
func TestCatalog(t *testing.T) {
	spec := enginetest.Spec(t, "qwen")
	for _, l := range spec.Languages {
		if _, ok := languages[l.Code]; !ok {
			t.Errorf("no number for the language %q", l.Code)
		}
	}
	for _, v := range spec.Voices {
		if _, ok := speakers[v.ID]; !ok {
			t.Errorf("no number for the voice %q", v.ID)
		}
	}
	if len(spec.Languages) != len(languages) || len(spec.Voices) != len(speakers) {
		t.Errorf("%d languages and %d voices in the catalog", len(spec.Languages), len(spec.Voices))
	}
	choice := core.Choice{Variant: "customvoice", Language: "en"}
	usual := settingsOf(enginetest.Input(spec, choice, ""))
	if none := settingsOf(core.Input{}); usual != none {
		t.Errorf("the defaults of the catalog are %+v, those of the engine %+v", usual, none)
	}
}

func TestWrongRequests(t *testing.T) {
	spec := enginetest.Spec(t, "qwen")
	for _, c := range []struct {
		name    string
		designs bool
		in      core.Input
		want    string
	}{
		{"unknown voice", false, core.Input{Language: "en", Voice: "zoe"}, "zoe"},
		{"no voice", false, core.Input{Language: "en"}, "voice"},
		{"unknown language", false, core.Input{Language: "tlh", Voice: "ryan"}, "doesn't speak this language"},
		{"no description", true, core.Input{Language: "en", Instruction: " "}, "Describe the voice"},
	} {
		e := &engine{options: core.LoadOptions{Spec: spec}, designs: c.designs, tokenizer: testTokenizer(t)}
		if _, err := e.newPrompt(c.in, text{}); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v", c.name, err)
		}
	}
}

// npy writes a table as NumPy does.
func npy(kind, shape string, numbers any) []byte {
	head := "{'descr': '" + kind + "', 'fortran_order': False, 'shape': " + shape + ", }"
	head += strings.Repeat(" ", 128-10-1-len(head)) + "\n"
	b := binary.LittleEndian.AppendUint16([]byte("\x93NUMPY\x01\x00"), uint16(len(head)))
	b, err := binary.Append(append(b, head...), binary.LittleEndian, numbers)
	if err != nil {
		panic(err)
	}
	return b
}

func TestTable(t *testing.T) {
	numbers := make([]float32, 3*width)
	halves := make([]uint16, 2*2*width)
	numbers[2*width+1], halves[3*width+2] = 0.5, uint16(math.Float32bits(-2)>>16)
	dir := t.TempDir()
	write := func(name string, b []byte) string {
		file := filepath.Join(dir, name)
		if err := os.WriteFile(file, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	sum := make([]float32, width)
	sum[1] = 1
	a, err := openTable(write("a ü.npy", npy("<f4", "(3, 2048)", numbers)), "<f4", 3, width)
	if err != nil {
		t.Fatal(err)
	}
	defer a.close()
	b, err := openTable(write("b.npy", npy("<u2", "(2, 2, 2048)", halves)), "<u2", 2, 2, width)
	if err != nil {
		t.Fatal(err)
	}
	defer b.close()
	if err := a.add(sum, 2); err != nil {
		t.Error(err)
	}
	if err := b.add(sum, 3); err != nil {
		t.Error(err)
	}
	if sum[1] != 1.5 || sum[2] != -2 {
		t.Error("got", sum[:4])
	}
	if a.add(sum, 3) == nil || a.add(sum, -1) == nil || b.add(sum, 4) == nil {
		t.Error("a row outside the table gave no error")
	}
	good := npy("<f4", "(3, 2048)", numbers)
	for name, bad := range map[string][]byte{
		"other shape": npy("<f4", "(4, 2048)", numbers), "other kind": npy("<f8", "(3, 2048)", numbers),
		"empty": nil, "cut in the head": good[:40], "another file": bytes.Repeat([]byte("x"), 200),
	} {
		if _, err := openTable(write("bad.npy", bad), "<f4", 3, width); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	short, err := openTable(write("short.npy", good[:len(good)-4]), "<f4", 3, width)
	if err != nil {
		t.Fatal(err)
	}
	defer short.close()
	if short.add(sum, 2) == nil {
		t.Error("a table that ends too soon gave no error")
	}
}

func TestLayer(t *testing.T) {
	l := layer{weights: []float32{1, 2, 3, 4, 0, 0, 0, 1}, bias: []float32{10, -1}}
	if got := l.of([]float32{1, 1, 1, 2}); !slices.Equal(got, []float32{24, 1}) {
		t.Error("got", got)
	}
}

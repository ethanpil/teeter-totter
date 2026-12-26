package phonon

import (
	"bufio"
	"encoding/json"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
)

var makers = textRules{normalize: true, prepare: true, partTokens: partTokens}

func loadTokenizer(t *testing.T) *tokenizer {
	t.Helper()
	tk, err := readTokenizer("testdata/tokenizer.json")
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

// TestLiven mixes two rows that cancel each other out in part.
func TestLiven(t *testing.T) {
	a, b := make([]float32, 3*voiceFrames), make([]float32, 3*voiceFrames)
	for i := range voiceFrames {
		wave := float32(math.Sin(float64(i)))
		a[i], b[i] = 5+wave, 1+3*float32(math.Cos(float64(i)))
		a[voiceFrames+i], b[voiceFrames+i] = wave, -wave // the mix does not vary at all
		a[2*voiceFrames+i], b[2*voiceFrames+i] = 2, 2
	}
	mix, err := enginekit.Mix([][]float32{a, b}, []float64{1, 1})
	if err != nil {
		t.Fatal(err)
	}
	liven(mix, [][]float32{a, b}, []float64{0.5, 0.5})
	_, ofA := spread(a[:voiceFrames])
	_, ofB := spread(b[:voiceFrames])
	if mean, got := spread(mix[:voiceFrames]); math.Abs(got-(ofA+ofB)/2) > 1e-5 || math.Abs(mean-3) > 0.05 {
		t.Errorf("mean %.3f and deviation %.3f, want 3 and %.3f", mean, got, (ofA+ofB)/2)
	}
	if rest := mix[voiceFrames:]; rest[0] != 0 || rest[voiceFrames] != 2 || slices.ContainsFunc(rest, func(x float32) bool { return x != 0 && x != 2 }) {
		t.Errorf("even rows became %v", rest)
	}
	alone := slices.Clone(a)
	if liven(alone, [][]float32{a, b}, []float64{1, 0}); !slices.Equal(alone, a) {
		t.Error("a mix of one voice differs from it")
	}
}

func wordsOf(parts []text) []string {
	var out []string
	for _, p := range parts {
		out = append(out, p.words)
	}
	return out
}

// TestText compares with the makers' own program.
func TestText(t *testing.T) {
	tk := loadTokenizer(t)
	f, err := os.Open("testdata/text.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows := 0
	lines := bufio.NewScanner(f)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var g struct {
			Normalized string
			Fitted     []struct {
				Prepared string
				Tokens   []int64
				Tail     int `json:"frames_after_eos"`
				Longest  int `json:"frame_budget"`
			}
		}
		if err := json.Unmarshal(lines.Bytes(), &g); err != nil {
			t.Fatal(err)
		}
		rows++
		got := tk.parts(g.Normalized, makers)
		if len(got) != len(g.Fitted) {
			t.Errorf("%q: %d parts, want %d", g.Normalized, len(got), len(g.Fitted))
			continue
		}
		for i, want := range g.Fitted {
			p := got[i]
			if p.words != want.Prepared || !slices.Equal(p.ids, want.Tokens) {
				t.Errorf("got  %q %v\nwant %q %v", p.words, p.ids, want.Prepared, want.Tokens)
			}
			if tail(p.words) != want.Tail || usualFrames(len(p.ids)) != want.Longest {
				t.Errorf("%q: tail %d and limit %d, want %d and %d", p.words, tail(p.words), usualFrames(len(p.ids)), want.Tail, want.Longest)
			}
		}
	}
	if err := lines.Err(); err != nil || rows < 400 {
		t.Errorf("%d rows, %v", rows, err)
	}
}

func TestRead(t *testing.T) {
	tk := loadTokenizer(t)
	raw := textRules{partTokens: partTokens}
	short := makers
	short.partTokens = 10
	for _, c := range []struct {
		text  string
		rules textRules
		want  []string
	}{
		{"it costs $5", makers, []string{"It costs 5 dollars."}},
		{"it costs\n $5", textRules{prepare: true, partTokens: 50}, []string{"It costs $5."}},
		{"it  costs $4.59, wow! ok", raw, []string{"it costs $4.59, wow! ok"}},
		{"One is here. Two is there. Three is gone.", makers, []string{"One is here. Two is there. Three is gone."}},
		{"One is here. Two is there. Three is gone.", short, []string{"One is here. Two is there.", "Three is gone."}},
		{"", makers, nil},
		{" \n ", raw, nil},
		{"?! …", makers, nil},
		{"-- 🙂", raw, nil},
	} {
		if got := wordsOf(tk.read(c.text, c.rules)); !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.text, got, c.want)
		}
	}
}

func TestLongTextIsCut(t *testing.T) {
	tk := loadTokenizer(t)
	squeeze := func(s string) string {
		return strings.ToLower(strings.Map(func(r rune) rune {
			if !speakable(r) {
				return -1
			}
			return r
		}, s))
	}
	for _, text := range []string{
		strings.Repeat("and then the ferry left without them ", 60),
		strings.Repeat("and then, the ferry left without them ", 60),
		strings.Repeat("abcdefghij", 90),
		strings.Repeat("日本語", 200),
	} {
		parts := tk.read(text, makers)
		if len(parts) < 2 {
			t.Errorf("%.20s: %d parts", text, len(parts))
		}
		for _, p := range parts {
			if len(p.ids) > sentenceTokens {
				t.Errorf("%d tokens in %q", len(p.ids), p.words)
			}
		}
		if got := squeeze(strings.Join(wordsOf(parts), "")); got != squeeze(text) {
			t.Errorf("got %q", got)
		}
	}
	for _, p := range tk.read(strings.Repeat("and then, the ferry left without them ", 60), makers)[1:] {
		if !strings.HasPrefix(p.words, "The ferry") {
			t.Errorf("not cut at a comma: %.30q", p.words)
		}
	}
}

// Text must not turn into the marks that control the model, nor into bytes of
// its own choice.
func TestTokenizerIgnoresNamesOfMarks(t *testing.T) {
	tk := loadTokenizer(t)
	for _, text := range []string{"<|u058|>", "\x00<|c001|>", "<0x41>", "a\xffb"} {
		ids := tk.encode(text)
		if slices.ContainsFunc(ids, func(id int64) bool { return id < firstByte }) || len(ids) < 3 {
			t.Errorf("%q: got %v", text, ids)
		}
		if got := tk.decode(ids); got != text {
			t.Errorf("%q came back as %q", text, got)
		}
	}
}

func TestDamagedTokenizer(t *testing.T) {
	good, err := os.ReadFile("testdata/tokenizer.json")
	if err != nil {
		t.Fatal(err)
	}
	for name, b := range map[string][]byte{
		"empty":      nil,
		"cut":        good[:len(good)/2],
		"other kind": []byte(strings.Replace(string(good), `"Unigram"`, `"BPE"`, 1)),
		"too short":  []byte(`{"model":{"type":"Unigram","vocab":[["a",0]]}}`),
		"bad row":    []byte(`{"model":{"type":"Unigram","vocab":[[0,"a"]]}}`),
	} {
		if _, err := parseTokenizer(b); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

func TestUnread(t *testing.T) {
	tk := loadTokenizer(t)
	for text, want := range map[string]string{
		"Café, 10:30 and 3/4.":  "",
		"Naïve [sic] [sic]":     "ï[]",
		"Привет, a_b":           "Привет_",
		"The price is 5 € here": "€",
	} {
		if got := tk.unread(text); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestUnsupported(t *testing.T) {
	spec := enginetest.Spec(t, "phonon")
	for text, want := range map[string]string{
		"I paid $3.50 — \"really\"? (Yes; at 10:30.)": "",
		"½ × 3² ≈ π, 5 °C, #1, 50 €, AT&T, a+b=c":     "",
		"Łódź, Señor, œuvre":                          "Łœ",
		"Привет 日本":                                   "Привет日本",
		"a_b ~ c^d":                                   "_^",
	} {
		if got := string(unsupported(spec, core.Choice{Language: "en"}, text)); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

// TestCharacterList checks the list of the description against the tokenizer.
func TestCharacterList(t *testing.T) {
	tk := loadTokenizer(t)
	var want []rune
	for r := rune('!'); r <= unicode.MaxRune; r++ {
		if tk.reads(r) {
			want = append(want, r)
		}
	}
	got := []rune(enginetest.Spec(t, "phonon").Options["characters"].(string))
	slices.Sort(got)
	if string(got) != string(want) {
		t.Errorf("got\n%s\nwant\n%s", string(got), string(want))
	}
}

func TestPace(t *testing.T) {
	last := math.Inf(1)
	for speed := 0.5; speed < 1.6; speed += 0.01 {
		p := float64(pace(speed))
		if p > last || p < -0.5 || p > 0.5 {
			t.Errorf("speed %.2f: %v after %v", speed, p, last)
		}
		last = p
	}
	if pace(1) != 0 || pace(0.1) != 0.5 || pace(9) != -0.5 {
		t.Errorf("got %v, %v and %v", pace(1), pace(0.1), pace(9))
	}
}

func TestParseVoice(t *testing.T) {
	good := make([]byte, 4*voiceWidth*voiceFrames)
	if v, err := parseVoice(good); err != nil || len(v) != voiceWidth*voiceFrames {
		t.Errorf("%d numbers, %v", len(v), err)
	}
	endless := slices.Clone(good)
	copy(endless[400:], []byte{0, 0, 0x80, 0x7f}) // infinity
	for name, b := range map[string][]byte{"empty": nil, "cut": good[:1000], "infinite": endless} {
		if _, err := parseVoice(b); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

package qwen

import (
	"context"
	"errors"
	"slices"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
)

// Numbers in the table for text.
const (
	messageStart = 151644
	messageEnd   = 151645
	assistant    = 77091
	newline      = 198
	textPad      = 151671
	textStart    = 151672
	textEnd      = 151673
)

// Numbers in the table for speech. Those below soundCodes are sounds.
const (
	soundCodes  = 2048
	speechCodes = 3072

	speechPad      = 2148
	speechStart    = 2149
	speechEnd      = 2150
	hintsFollow    = 2154 // "think" in the program of the makers
	noHints        = 2155
	hintsStart     = 2156
	hintsEnd       = 2157
	beijingDialect = 2074
	sichuanDialect = 2062
)

// languages has the number of each language. "und" lets the model find out.
var languages = map[string]int64{
	"und": 0, "zh": 2055, "en": 2050, "ja": 2058, "ko": 2064, "de": 2053,
	"fr": 2061, "ru": 2069, "pt": 2071, "es": 2054, "it": 2070,
}

type speaker struct {
	code int64
	// dialect is what the speaker makes of Chinese, or 0.
	dialect int64
}

var speakers = map[string]speaker{
	"vivian": {code: 3065}, "serena": {code: 3066}, "uncle_fu": {code: 3010},
	"dylan": {2878, beijingDialect}, "eric": {2875, sichuanDialect},
	"ryan": {code: 3061}, "aiden": {code: 2861}, "ono_anna": {code: 2873}, "sohee": {code: 2864},
}

// prompt is what the language model reads before it speaks.
type prompt struct {
	instruction []int64 // a style, or the description of a voice; may be empty
	words       []int64
	language    int64 // 0 = the model finds out
	speaker     int64 // 0 = the instruction describes the voice
}

// newPrompt checks the choices of a request.
func (e *engine) newPrompt(in core.Input, t text) (prompt, error) {
	language, ok := languages[in.Language]
	if !ok {
		return prompt{}, core.Userf(nil, "%s does not speak this language (%s).", e.options.Spec.Name, in.Language)
	}
	p := prompt{words: t.ids, language: language, instruction: e.tokenizer.instruction(in.Instruction)}
	if e.designs {
		if len(p.instruction) == 0 {
			return prompt{}, core.Userf(nil, "Describe the voice you want first.")
		}
		return p, nil
	}
	who, ok := speakers[in.Voice]
	if !ok {
		return prompt{}, enginekit.UnknownVoice(e.options.Spec, in.Voice)
	}
	p.speaker = who.code
	if who.dialect != 0 && (in.Language == "zh" || in.Language == "und") {
		p.language = who.dialect
	}
	return p, nil
}

// position is one place of the prompt: the sum of a row for text and one for speech.
type position struct{ text, speech int64 }

const nothing = -1 // no row for speech

func (p prompt) positions() []position {
	var out []position
	for _, id := range append(slices.Clone(p.instruction), messageStart, assistant, newline) {
		out = append(out, position{id, nothing})
	}
	hints := []int64{noHints, hintsStart, hintsEnd}
	if p.language != 0 {
		hints = []int64{hintsFollow, hintsStart, p.language, hintsEnd}
	}
	if p.speaker != 0 {
		hints = append(hints, p.speaker)
	}
	for _, id := range hints {
		out = append(out, position{textPad, id})
	}
	out = append(out, position{textStart, speechPad})
	for _, id := range p.words {
		out = append(out, position{id, speechPad})
	}
	return append(out, position{textEnd, speechPad}, position{textPad, speechStart})
}

// tables turn numbers into what the language model reads.
type tables struct {
	text, speech, details *table
	projection            projection
	pad                   []float32 // the text while speech is written
}

func openTables(o core.LoadOptions) (t *tables, err error) {
	t = &tables{}
	defer func() {
		if err != nil {
			t, err = nil, errors.Join(err, t.close())
		}
	}()
	for _, f := range []struct {
		name, kind string
		to         **table
		shape      []int64
	}{
		{"text_embed_bf16.npy", "<u2", &t.text, []int64{151936, width}},
		{"talker_codec_embed.npy", "<f4", &t.speech, []int64{speechCodes, width}},
		{"cp_codec_embeds.npy", "<u2", &t.details, []int64{details, soundCodes, width}},
	} {
		name, err := enginekit.OnlyFile(o, f.name)
		if err != nil {
			return t, err
		}
		if *f.to, err = openTable(name, f.kind, f.shape...); err != nil {
			return t, err
		}
	}
	name, err := enginekit.OnlyFile(o, "text_projection.npz")
	if err != nil {
		return t, err
	}
	if t.projection, err = readProjection(name); err != nil {
		return t, err
	}
	t.pad, err = t.word(textPad)
	return t, err
}

func (t *tables) close() error {
	return errors.Join(t.text.close(), t.speech.close(), t.details.close())
}

func (t *tables) word(id int64) ([]float32, error) {
	row := make([]float32, width)
	if err := t.text.add(row, id); err != nil {
		return nil, err
	}
	return t.projection.of(row), nil
}

// rows looks a prompt up. Many positions have the same text, which is computed once.
func (t *tables) rows(ctx context.Context, places []position) ([]float32, error) {
	known := map[int64][]float32{textPad: t.pad}
	out := make([]float32, 0, len(places)*width)
	for _, p := range places {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if known[p.text] == nil {
			row, err := t.word(p.text)
			if err != nil {
				return nil, err
			}
			known[p.text] = row
		}
		out = append(out, known[p.text]...)
		if p.speech == nothing {
			continue
		}
		if err := t.speech.add(out[len(out)-width:], p.speech); err != nil {
			return nil, err
		}
	}
	return out, nil
}

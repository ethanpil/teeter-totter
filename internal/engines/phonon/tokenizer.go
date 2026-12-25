package phonon

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
	"unicode"

	"github.com/ethanpil/teeter-totter/internal/engines/enginekit"
)

// tokenizer splits text into the 4000 pieces of a "unigram" model. A character
// without a piece becomes one token for each of its bytes, which the model
// mostly skips or garbles.
//
// The normalizer block in tokenizer.json is not used: package spoken does its
// work, as in the makers' own program.
type tokenizer struct {
	pieces []piece
	words  enginekit.Pieces[float64] // the pieces that text can become
}

type piece struct {
	text  string
	score float64
}

// The first pieces are not words: marks for control, then one for every byte.
const (
	firstByte = 404
	firstWord = firstByte + 256

	pieceCount = 4000
	space      = "▁" // stands for a space in pieces

	maxTokenizerBytes = 4 << 20
)

func readTokenizer(file string) (*tokenizer, error) {
	st, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	if st.Size() > maxTokenizerBytes {
		return nil, errors.New("tokenizer.json is too large")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	t, err := parseTokenizer(b)
	if err != nil {
		return nil, fmt.Errorf("tokenizer.json: %w", err)
	}
	return t, nil
}

func (p *piece) UnmarshalJSON(b []byte) error {
	return json.Unmarshal(b, &[]any{&p.text, &p.score})
}

func parseTokenizer(b []byte) (*tokenizer, error) {
	var file struct {
		Model struct {
			Type  string
			Vocab []piece
		}
	}
	if err := json.Unmarshal(b, &file); err != nil {
		return nil, err
	}
	pieces := file.Model.Vocab
	if file.Model.Type != "Unigram" || len(pieces) != pieceCount || pieces[firstByte].text != "<0x00>" || pieces[firstWord].text != space {
		return nil, fmt.Errorf("unknown kind %q with %d pieces", file.Model.Type, len(pieces))
	}
	t := &tokenizer{pieces: pieces}
	for id := firstWord; id < len(pieces); id++ {
		t.words.Add(pieces[id].text, id, pieces[id].score)
	}
	return t, nil
}

// encode returns the tokens of a text. Words are split one by one, as the makers'
// tokenizer does.
func (t *tokenizer) encode(text string) []int64 {
	if text == "" {
		return nil
	}
	var ids []int64
	for word := range strings.SplitSeq(text, " ") {
		for _, p := range t.words.Split(space + word) {
			if p.ID >= 0 {
				ids = append(ids, int64(p.ID))
				continue
			}
			for _, b := range []byte(p.Text) {
				ids = append(ids, firstByte+int64(b))
			}
		}
	}
	return ids
}

// decode returns the text of tokens without the space in front.
func (t *tokenizer) decode(ids []int64) string {
	var out []byte
	for _, id := range ids {
		if id < firstWord {
			out = append(out, byte(id-firstByte))
		} else {
			out = append(out, t.pieces[id].text...)
		}
	}
	return strings.TrimPrefix(strings.ReplaceAll(string(out), space, " "), " ")
}

// readable are characters that have no piece but are read well in their usual
// places, such as the colon in "10:30".
const readable = ":/"

// foreign reports letters of other scripts. Some have a piece, but the model was
// only taught English.
func foreign(r rune) bool {
	return (unicode.IsLetter(r) || unicode.IsMark(r)) && !unicode.Is(unicode.Latin, r)
}

// unread lists the characters of a text that the model does not know, each once.
func (t *tokenizer) unread(text string) string {
	var out strings.Builder
	for _, r := range text {
		if t.reads(r) || unicode.IsSpace(r) || strings.ContainsRune(out.String(), r) {
			continue
		}
		out.WriteRune(r)
	}
	return out.String()
}

func (t *tokenizer) reads(r rune) bool {
	return t.words.Has(string(r)) && !foreign(r) && string(r) != space || strings.ContainsRune(readable, r)
}

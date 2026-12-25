package pocket

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// tokenizer splits text into the pieces of a SentencePiece "unigram" model, the
// only kind Pocket TTS uses. Characters without a piece become one token for
// each of their bytes, and the model was never taught what those mean.
type tokenizer struct {
	pieces  []piece
	ids     map[string]int // ordinary pieces only
	longest int            // of these, in characters
	unknown float32        // score of a character without a piece
	bytes   [256]int
}

type piece struct {
	text  string
	score float32
	kind  int
}

const (
	kindNormal  = 1
	kindControl = 3
	kindByte    = 6

	space = "▁" // stands for a space in pieces
)

const maxTokenizerBytes = 16 << 20

func readTokenizer(file string) (*tokenizer, error) {
	st, err := os.Stat(file)
	if err != nil {
		return nil, err
	}
	if st.Size() > maxTokenizerBytes {
		return nil, errors.New("tokenizer.model is too large")
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	return parseTokenizer(b)
}

// parseTokenizer reads the content of a tokenizer.model file.
func parseTokenizer(b []byte) (*tokenizer, error) {
	t := &tokenizer{ids: map[string]int{}}
	settings := map[int]uint64{}
	err := protoFields(b, func(field int, v uint64, data []byte) error {
		switch field {
		case 1:
			p, err := parsePiece(data)
			t.pieces = append(t.pieces, p)
			return err
		case 2, 3: // trainer and normalizer; their fields are told apart by 100
			return protoFields(data, func(f int, v uint64, _ []byte) error {
				settings[100*field+f] = v
				return nil
			})
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("tokenizer.model: %w", err)
	}
	if kind, given := settings[203]; given && kind != 1 {
		return nil, errors.New("tokenizer.model is not a unigram model")
	}
	if keep, given := settings[304]; !given || keep != 0 {
		return nil, errors.New("tokenizer.model removes spaces, which is not supported")
	}
	return t, t.index()
}

func parsePiece(b []byte) (piece, error) {
	p := piece{kind: kindNormal}
	err := protoFields(b, func(field int, v uint64, data []byte) error {
		switch field {
		case 1:
			p.text = string(data)
		case 2:
			p.score = math.Float32frombits(uint32(v))
		case 3:
			p.kind = int(v)
		}
		return nil
	})
	return p, err
}

func (t *tokenizer) index() error {
	found := 0
	for id, p := range t.pieces {
		switch p.kind {
		case kindNormal:
			t.ids[p.text] = id
			t.longest = max(t.longest, utf8.RuneCountInString(p.text))
			t.unknown = min(t.unknown, p.score)
		case kindByte: // "<0x41>"
			v, err := strconv.ParseUint(strings.Trim(p.text, "<>"), 0, 8)
			if err != nil {
				return fmt.Errorf("tokenizer.model: %w", err)
			}
			t.bytes[v] = id
			found++
		}
	}
	if found != 256 || len(t.ids) == 0 {
		return fmt.Errorf("tokenizer.model has %d pieces and %d bytes", len(t.ids), found)
	}
	t.unknown -= 10
	return nil
}

// protoFields walks through a protobuf message. Numbers arrive in v, everything
// with a length in data.
func protoFields(b []byte, visit func(field int, v uint64, data []byte) error) error {
	damaged := errors.New("damaged protobuf data")
	for len(b) > 0 {
		tag, n := binary.Uvarint(b)
		if n <= 0 {
			return damaged
		}
		b = b[n:]
		var v uint64
		var data []byte
		switch size := 0; tag & 7 {
		case 0:
			if v, size = binary.Uvarint(b); size <= 0 {
				return damaged
			}
			b = b[size:]
		case 1:
			if len(b) < 8 {
				return damaged
			}
			v, b = binary.LittleEndian.Uint64(b), b[8:]
		case 2:
			length, size := binary.Uvarint(b)
			if size <= 0 || length > uint64(len(b)-size) {
				return damaged
			}
			data, b = b[size:size+int(length)], b[size+int(length):]
		case 5:
			if len(b) < 4 {
				return damaged
			}
			v, b = uint64(binary.LittleEndian.Uint32(b)), b[4:]
		default:
			return damaged
		}
		if err := visit(int(tag>>3), v, data); err != nil {
			return err
		}
	}
	return nil
}

// encode finds the split with the best sum of scores. On a tie the split found
// first wins, trying short pieces before long ones, as SentencePiece does.
func (t *tokenizer) encode(text string) []int64 {
	if text == "" {
		return nil
	}
	runes := []rune(space + strings.ReplaceAll(text, " ", space))
	type step struct {
		score float32
		from  int // -1 = not reached
		id    int // -1 = unknown character
	}
	best := make([]step, len(runes)+1)
	for i := 1; i < len(best); i++ {
		best[i].from = -1
	}
	offer := func(from, to, id int, score float32) {
		if score += best[from].score; best[to].from < 0 || score > best[to].score {
			best[to] = step{score, from, id}
		}
	}
	for i := range runes {
		single := false
		for n := 1; n <= min(t.longest, len(runes)-i); n++ {
			if id, ok := t.ids[string(runes[i:i+n])]; ok {
				offer(i, i+n, id, t.pieces[id].score)
				single = single || n == 1
			}
		}
		if !single {
			offer(i, i+1, -1, t.unknown)
		}
	}
	var ids []int64 // from the last to the first
	for i := len(runes); i > 0; i = best[i].from {
		if best[i].id >= 0 {
			ids = append(ids, int64(best[i].id))
			continue
		}
		raw := string(runes[best[i].from:i])
		for k := len(raw) - 1; k >= 0; k-- {
			ids = append(ids, int64(t.bytes[raw[k]]))
		}
	}
	for i, j := 0, len(ids)-1; i < j; i, j = i+1, j-1 {
		ids[i], ids[j] = ids[j], ids[i]
	}
	return ids
}

// decode returns the text of tokens without the space in front. A character that
// was cut in half gives one replacement character for every byte.
func (t *tokenizer) decode(ids []int64) string {
	var out strings.Builder
	var raw []byte
	flush := func() {
		if utf8.Valid(raw) {
			out.Write(raw)
		} else {
			out.WriteString(strings.Repeat(string(utf8.RuneError), len(raw)))
		}
		raw = raw[:0]
	}
	for _, id := range ids {
		p := t.pieces[id]
		if p.kind == kindByte {
			v, _ := strconv.ParseUint(strings.Trim(p.text, "<>"), 0, 8) // checked by index
			raw = append(raw, byte(v))
			continue
		}
		flush()
		if p.kind != kindControl {
			out.WriteString(p.text)
		}
	}
	flush()
	return strings.TrimPrefix(strings.ReplaceAll(out.String(), space, " "), " ")
}

// unread lists the characters of a text that have no piece, each once, except
// for marks that make no difference.
func (t *tokenizer) unread(text string) string {
	var out strings.Builder
	for _, r := range text {
		if _, ok := t.ids[string(r)]; !ok && !unicode.IsSpace(r) && !strings.ContainsRune(silent+out.String(), r) {
			out.WriteRune(r)
		}
	}
	return out.String()
}

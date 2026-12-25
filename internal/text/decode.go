package text

import (
	"bytes"
	"encoding/binary"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// Decode reads the bytes of a text file: UTF-8, UTF-16 with or without a byte
// order mark, or the old Windows encoding for Western languages. Line ends
// become "\n".
func Decode(data []byte) (string, error) {
	s, err := decode(data)
	if err != nil {
		return "", err
	}
	return strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(s), nil
}

func decode(data []byte) (string, error) {
	switch {
	case bytes.HasPrefix(data, []byte{0xEF, 0xBB, 0xBF}):
		return strings.ToValidUTF8(string(data[3:]), string(replacementChar)), nil
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE, 0, 0}):
		return "", errNotText
	case bytes.HasPrefix(data, []byte{0xFF, 0xFE}):
		return decodeUTF16(data[2:], binary.LittleEndian), nil
	case bytes.HasPrefix(data, []byte{0xFE, 0xFF}):
		return decodeUTF16(data[2:], binary.BigEndian), nil
	}
	if order := guessUTF16(data); order != nil {
		return decodeUTF16(data, order), nil
	}
	if bytes.IndexByte(data, 0) >= 0 {
		return "", errNotText
	}
	if utf8.Valid(data) {
		return string(data), nil
	}
	plain, err := charmap.Windows1252.NewDecoder().Bytes(data)
	if err != nil {
		return "", core.Userf(err, "This file could not be read. Save it as UTF-8 text and try again.")
	}
	return string(plain), nil
}

var errNotText = core.Userf(nil, "This does not look like a text file. Open a .txt or .md file.")

func decodeUTF16(data []byte, order binary.ByteOrder) string {
	units := make([]uint16, len(data)/2)
	for i := range units {
		units[i] = order.Uint16(data[2*i:])
	}
	return string(utf16.Decode(units))
}

// guessUTF16 recognises UTF-16 without a byte order mark by the zero bytes
// beside Latin letters and spaces.
func guessUTF16(data []byte) binary.ByteOrder {
	sample := data[:min(len(data), 4096)&^1]
	if len(sample) < 4 {
		return nil
	}
	var zeros [2]int
	for i, c := range sample {
		if c == 0 {
			zeros[i%2]++
		}
	}
	most := len(sample) / 5
	switch {
	case zeros[1] > most && zeros[0] == 0:
		return binary.LittleEndian
	case zeros[0] > most && zeros[1] == 0:
		return binary.BigEndian
	}
	return nil
}

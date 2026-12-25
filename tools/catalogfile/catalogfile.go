// Package catalogfile writes model descriptions for the catalog folder.
package catalogfile

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// Encode writes one voice, language and file per line, so that changes are easy
// to review.
func Encode(spec core.ModelSpec) ([]byte, error) {
	lists := []struct {
		name  string
		lines []string
	}{{name: "languages"}, {name: "voices"}, {name: "files"}}
	var err error
	if lists[0].lines, err = lines(spec.Languages); err != nil {
		return nil, err
	}
	if lists[1].lines, err = lines(spec.Voices); err != nil {
		return nil, err
	}
	if lists[2].lines, err = lines(spec.Files); err != nil {
		return nil, err
	}
	spec.Languages, spec.Voices, spec.Files = []core.Language{}, []core.Voice{}, []core.File{}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(spec); err != nil {
		return nil, err
	}
	text := buf.String()
	for _, l := range lists {
		full := "\"" + l.name + "\": [\n    " + strings.Join(l.lines, ",\n    ") + "\n  ]"
		text = strings.Replace(text, "\n  \""+l.name+"\": []", "\n  "+full, 1)
	}
	return []byte(text), nil
}

func lines[T any](items []T) ([]string, error) {
	var out []string
	for _, it := range items {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(it); err != nil {
			return nil, err
		}
		out = append(out, strings.TrimSpace(buf.String()))
	}
	return out, nil
}

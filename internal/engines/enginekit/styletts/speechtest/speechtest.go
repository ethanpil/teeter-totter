// Package speechtest checks with speech recognition that Kokoro and Kitten can be
// understood in every language.
package speechtest

import (
	_ "embed"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/engines/enginekit/enginetest"
)

//go:embed sentences.json
var sentencesJSON []byte

// Check loads the choice, lets the voices take turns with the test sentences of
// its language, and fails when more than the share most of the words are wrong.
func Check(t *testing.T, spec *core.ModelSpec, choice core.Choice, voices []string, most float64) {
	t.Helper()
	var all map[string][]string
	if err := json.Unmarshal(sentencesJSON, &all); err != nil {
		t.Fatal(err)
	}
	sentences := all[choice.Language]
	if len(sentences) == 0 {
		t.Fatalf("no test sentences for %s", choice.Language)
	}
	e := enginetest.Load(t, spec, choice)
	next, wrong := 0, 0.0
	parts := recordings(choice.Language, sentences)
	for _, part := range parts {
		var pcm []float32
		for _, s := range part {
			choice.Voice = voices[next%len(voices)]
			next++
			p, _ := enginetest.Speak(t, e, enginetest.Input(spec, choice, s))
			pcm = append(append(pcm, p...), make([]float32, spec.SampleRate/2)...)
		}
		wrong += enginetest.WordErrors(t, pcm, spec.SampleRate, strings.Join(part, " "), choice.Language[:2])
	}
	if wrong /= float64(len(parts)); wrong > most {
		t.Errorf("%.0f%% of the words are wrong", wrong*100)
	}
}

// recordings groups the sentences that are transcribed together. Whisper leaves
// out whole sentences of long Hindi recordings, so there it gets one at a time.
func recordings(language string, sentences []string) [][]string {
	if language == "hi-IN" {
		return slices.Collect(slices.Chunk(sentences, 1))
	}
	return [][]string{sentences}
}

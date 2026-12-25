package enginekit

import (
	"fmt"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// CutOff notes that a model was stopped after so many seconds, because it did not
// find the end of words.
func CutOff(t *core.Trace, seconds float64, words string) {
	t.Incomplete = true
	t.Notes = append(t.Notes, fmt.Sprintf("The model did not find the end of a part, so it was stopped after %.0f seconds. "+
		"Listen to it, and make it again if words are missing or strange: %s", seconds, words))
}

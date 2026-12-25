package voices

import (
	"fmt"
	"slices"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

const (
	leastSpeech   = 5.0  // seconds; with less the copy is not like the person
	enoughSpeech  = 10.0 // seconds
	quietVoice    = -38  // LUFS; ordinary recordings have -30 to -15
	noisy         = 28.0 // dB; quiet rooms with ordinary microphones have 37 or more
	longStop      = 2.0  // seconds
	mostlySilence = 0.5
)

const (
	severe   = "error" // the recording cannot be used
	warning  = "warning"
	harmless = "info"
)

// remedy says what to do, for a recording made here and for an opened file.
type remedy struct{ again, other string }

func (h heard) findings(opened bool) []core.TakeCheck {
	var out []core.TakeCheck
	add := func(when bool, kind, severity, problem string, r remedy) {
		if !when {
			return
		}
		advice := r.again
		if opened {
			advice = r.other
		}
		out = append(out, core.TakeCheck{Kind: kind, Severity: severity, Message: problem + " " + advice})
	}
	if h.empty {
		add(true, "silence", severe, "No voice could be made out in this recording.", remedy{
			"Check that the right microphone is chosen, speak close to it, and record again.",
			"Choose one in which one person speaks clearly.",
		})
		return out
	}
	add(h.speech < leastSpeech, "short", severe, fmt.Sprintf("This recording has %s of speech, which is too little to copy a voice.", little(h.speech)), remedy{
		"Record again and read the whole text.", "Choose one with 10 to 30 seconds of speech.",
	})
	add(h.distorted, "loud", warning, "The voice was too loud for the microphone, so it sounds distorted, and the copy will too.", remedy{
		"Move back a little or turn the microphone down, and record again.", "Choose another recording if you can.",
	})
	add(h.overNoise < noisy, "noise", warning, "There is noise in the background, and the copy will have it too.", remedy{
		"Switch off fans and music, close the window, move closer to the microphone, and record again.", "Choose a cleaner recording if you can.",
	})
	add(h.cutAtStart, "cut", warning, "The recording begins in the middle of a sound.", remedy{
		"Record again, and wait a second before you begin to speak.", "Choose one that begins with a short silence if you can.",
	})
	add(h.cutAtEnd, "cut", warning, "The recording ends in the middle of a sound, and the copy may stumble because of it.", remedy{
		"Record again, and wait a second before you stop.", "Choose one that ends with a short silence if you can.",
	})
	add(h.loudness < quietVoice, "quiet", warning, "The voice is very quiet.", remedy{
		"Move closer to the microphone or turn it up, and record again.", "Leave the option to even out the loudness on, or choose a louder recording.",
	})
	add(h.speech >= leastSpeech && h.speech < enoughSpeech, "short", warning, fmt.Sprintf("This recording has %s of speech.", little(h.speech)), remedy{
		"It can be used, but 10 to 30 seconds usually sound more like you.", "It can be used, but 10 to 30 seconds usually give a better likeness.",
	})
	switch {
	case h.stops > mostlySilence:
		add(true, "silence", warning, "More than half of this recording is silence.", remedy{
			"Record again and read the text without long stops.", "Choose one with fewer pauses if you can.",
		})
	case h.longStop > longStop:
		add(true, "gaps", warning, fmt.Sprintf("There is a stop of %s between the words, and the copy may do the same.", seconds(h.longStop)), remedy{
			"Record again and read the text without long stops.", "Choose one with fewer pauses if you can.",
		})
	}
	add(h.shortened, "long", harmless, "The models use no more than the first 30 seconds of speech, and some only 15.", remedy{
		"The rest is kept, but it changes nothing.", "If the voice sounds better later on, cut out that part and open it instead.",
	})
	return worstFirst(out)
}

func worstFirst(list []core.TakeCheck) []core.TakeCheck {
	order := []string{severe, warning, harmless}
	slices.SortStableFunc(list, func(a, b core.TakeCheck) int {
		return slices.Index(order, a.Severity) - slices.Index(order, b.Severity)
	})
	return list
}

func usable(findings []core.TakeCheck) bool {
	return !slices.ContainsFunc(findings, func(f core.TakeCheck) bool { return f.Severity == severe })
}

func little(s float64) string {
	if s < 1 {
		return "less than a second"
	}
	return "only " + seconds(s)
}

// seconds never rounds 9.7 up to a number that would be enough.
func seconds(s float64) string {
	if n := int(s); n != 1 {
		return fmt.Sprintf("%d seconds", n)
	}
	return "1 second"
}

// peaks sums the sound up in at most n values, for a drawing.
func peaks(c sound.Clip, n int) []float64 {
	out := []float64{}
	for part := range slices.Chunk(c.PCM, max(1, (len(c.PCM)+n-1)/n)) {
		out = append(out, float64(int(min(sound.Peak(part), 1)*1000))/1000)
	}
	return out
}

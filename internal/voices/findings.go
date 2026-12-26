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

// findings says what is wrong and what to do about it. An opened file cannot be
// recorded again, so it gets other advice.
func (h heard) findings(opened bool) []core.TakeCheck {
	var out []core.TakeCheck
	add := func(when bool, kind, severity, recorded, file string) {
		if !when {
			return
		}
		message := recorded
		if opened {
			message = file
		}
		out = append(out, core.TakeCheck{Kind: kind, Severity: severity, Message: message})
	}
	if h.empty {
		add(true, "silence", severe, "No voice found. Check your microphone and record again.", "No voice found. Open another file.")
		return out
	}
	add(h.speech < leastSpeech, "short", severe,
		"Too little speech. Record again and read the whole text.", "Too little speech. Open a file with 10–30 seconds.")
	add(h.distorted, "loud", warning,
		"Distorted sound. Move back a little and record again.", "Distorted sound. Try another file.")
	add(h.overNoise < noisy, "noise", warning,
		"Background noise. Record again in a quieter room.", "Background noise. Try another file.")
	add(h.cutAtStart, "cut", warning,
		"Start is cut off. Wait a second before you speak.", "Start is cut off. Try another file.")
	add(h.cutAtEnd, "cut", warning,
		"End is cut off. Wait a second before you stop.", "End is cut off. Try another file.")
	add(h.loudness < quietVoice, "quiet", warning,
		"Very quiet. Move closer and record again.", "Very quiet. Keep “Even out volume” on.")
	const short = "Short. 10–30 seconds of speech usually works better."
	add(h.speech >= leastSpeech && h.speech < enoughSpeech, "short", warning, short, short)
	switch {
	case h.stops > mostlySilence:
		add(true, "silence", warning, "Mostly silence. Record again without long pauses.", "Mostly silence. Try another file.")
	case h.longStop > longStop:
		pause := fmt.Sprintf("Pause of %.0f seconds.", h.longStop)
		add(true, "gaps", warning, pause+" Record again without long pauses.", pause+" Try another file.")
	}
	const long = "At most the first 30 seconds are used"
	add(h.shortened, "long", harmless, long, long)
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

// peaks sums the sound up in at most n values, for a drawing.
func peaks(c sound.Clip, n int) []float64 {
	out := []float64{}
	for part := range slices.Chunk(c.PCM, max(1, (len(c.PCM)+n-1)/n)) {
		out = append(out, float64(int(min(sound.Peak(part), 1)*1000))/1000)
	}
	return out
}

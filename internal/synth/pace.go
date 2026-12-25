package synth

import "math"

const (
	// priorChars is how much the first guess weighs, in characters of text. It
	// is about one sentence, so real figures take over quickly.
	priorChars = 80
	// overdue is the share of its expected time that a section still gets once
	// that time has passed.
	overdue = 0.2
)

// pace predicts work and sound from the length of a text. It begins with a
// guess and learns from every finished section.
type pace struct {
	workGuess  float64 // seconds of work for one character; 0 = unknown
	soundGuess float64 // seconds of sound for one character

	chars, work, sound float64 // finished so far
}

func (p *pace) add(chars int, work, sound float64) {
	p.chars += float64(chars)
	p.work += work
	p.sound += sound
}

// workFor returns the expected seconds of work. known is false before the
// first section of a model without any figures.
func (p *pace) workFor(chars int) (secs float64, known bool) {
	if p.workGuess <= 0 {
		if p.chars == 0 {
			return 0, false
		}
		return p.work / p.chars * float64(chars), true
	}
	return blend(p.workGuess, p.work, p.chars) * float64(chars), true
}

func (p *pace) soundFor(chars int) float64 {
	return blend(p.soundGuess, p.sound, p.chars) * float64(chars)
}

func blend(guess, total, chars float64) float64 {
	return (guess*priorChars + total) / (priorChars + chars)
}

// part is work that is still to do, and the sound that comes out of it.
type part struct{ work, sound float64 }

const (
	// workMargin allows for parts that take longer than expected.
	workMargin = 1.15
	// headroom is the sound, in seconds, that must be there to begin with.
	headroom = 0.3
)

// startDelay returns how long playback has to wait so that it never catches up
// with the model. buffered is the sound that is there, in seconds; rest arrives
// part by part, each when its work is done. Zero or less means: play now.
func startDelay(buffered float64, rest []part) float64 {
	if len(rest) == 0 {
		return 0
	}
	delay, worked := headroom-buffered, 0.0
	for _, p := range rest {
		worked += p.work * workMargin
		delay = max(delay, worked-buffered)
		buffered += p.sound
	}
	return delay
}

// streamed cuts a part into pieces of about a second, for models that deliver
// sound while they work.
func streamed(p part) []part {
	n := max(1, math.Ceil(p.sound))
	out := make([]part, int(n))
	for i := range out {
		out[i] = part{p.work / n, p.sound / n}
	}
	return out
}

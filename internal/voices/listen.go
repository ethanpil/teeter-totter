package voices

import (
	"cmp"
	"slices"

	"github.com/ethanpil/teeter-totter/internal/sound"
)

// The limits below were set with recordings of 40 people on their own
// microphones, as they are and with noise, clipping, cuts and other gains added.
const (
	frameTime = 0.02 // seconds
	margin    = 0.2  // seconds of silence left around the speech
	longest   = 30.0 // seconds; no model listens to more

	digitalSilence = -100 // LUFS; quieter than any microphone
	noVoice        = 8.0  // dB between the loud and the quiet parts of steady noise, at most
	aboveNoise     = 8.0  // dB from the background noise to the quietest speech
	belowLoud      = 35.0 // dB from the loudest to the quietest speech
	shortestSound  = 3    // frames; a click is shorter
	edgeSound      = 5    // frames; a word that is cut off is longer than a click at the edge
	stop           = 0.5  // seconds; shorter gaps belong to fluent speech
)

// span is a range of frames.
type span struct{ from, to int }

func (s span) seconds() float64 { return float64(s.to-s.from) * frameTime }

// heard is what was found out about a recording. Everything but total describes
// the part that the models get.
type heard struct {
	total      float64 // seconds of the whole recording
	from, to   int     // the part for the models, in samples
	empty      bool    // no voice; the rest is not set
	shortened  bool    // there was more speech than the models use
	speech     float64 // seconds, long stops left out
	stops      float64 // share of the time taken by long stops
	longStop   float64 // seconds
	overNoise  float64 // dB from the background noise to the voice
	loudness   float64 // LUFS
	distorted  bool
	cutAtStart bool
	cutAtEnd   bool
}

// listen finds the speech in a recording and measures it.
func listen(c sound.Clip) heard {
	total := c.Seconds()
	h, words := measure(c)
	if most := int(longest / frameTime); !h.empty && words[len(words)-1].to-words[0].from > most {
		end := lastPause(words, words[0].from+most) + int(margin/frameTime)
		c.PCM = c.PCM[:min(len(c.PCM), end*frameSize(c.SampleRate))]
		h, _ = measure(c)
		h.shortened, h.cutAtEnd = true, false
	}
	h.total = total
	return h
}

func frameSize(rate int) int { return int(frameTime * float64(rate)) }

// lastPause returns the end of the last sound that stops before the frame limit.
// When speech goes on without a pause for most of the time, it is limit itself.
func lastPause(words []span, limit int) int {
	for i, w := range slices.Backward(words) {
		if w.to <= limit && i+1 < len(words) && words[i+1].from-w.to >= int(margin/frameTime) && w.to-words[0].from >= (limit-words[0].from)/2 {
			return w.to
		}
	}
	return limit
}

func measure(c sound.Clip) (heard, []span) {
	size := frameSize(c.SampleRate)
	levels := sound.Levels(c.PCM, c.SampleRate, size)
	noise, loud := noiseAndVoice(levels)
	words := soundsAbove(levels, max(noise+aboveNoise, loud-belowLoud))
	if loud-noise < noVoice || len(words) == 0 {
		return heard{empty: true}, nil
	}
	first, last := words[0], words[len(words)-1]
	pad := int(margin * float64(c.SampleRate))
	h := heard{
		from: max(0, first.from*size-pad), to: min(len(c.PCM), last.to*size+pad),
		overNoise: loud - noise,
	}
	h.addStops(words)
	part := c.PCM[h.from:h.to]
	h.loudness = sound.Loudness(part, c.SampleRate)
	h.distorted = distorted(part, c.SampleRate)
	isSpeech := func(level float64) bool { return level > max(loud-20, noise+10) }
	h.cutAtStart = first.from == 0 && first.to >= edgeSound && isSpeech(levels[0])
	h.cutAtEnd = last.to == len(levels) && last.to-last.from >= edgeSound && isSpeech(levels[len(levels)-1])
	return h, words
}

// noiseAndVoice returns the levels of the background noise and of the voice.
// Some programs write digital silence where nobody speaks, which says nothing
// about the noise.
func noiseAndVoice(levels []float64) (noise, voice float64) {
	sorted := slices.Sorted(slices.Values(levels))
	quiet, _ := slices.BinarySearch(sorted, digitalSilence)
	sorted = sorted[quiet:]
	if len(sorted) == 0 {
		return 0, 0
	}
	return sorted[len(sorted)/20], sorted[len(sorted)*19/20]
}

// soundsAbove lists the stretches of frames above a level, without clicks.
func soundsAbove(levels []float64, threshold float64) []span {
	var out []span
	from := -1
	for i := range len(levels) + 1 {
		loud := i < len(levels) && levels[i] > threshold
		if loud && from < 0 {
			from = i
		}
		if !loud && from >= 0 {
			if i-from >= shortestSound {
				out = append(out, span{from, i})
			}
			from = -1
		}
	}
	return out
}

func (h *heard) addStops(words []span) {
	all := span{words[0].from, words[len(words)-1].to}.seconds()
	silent := 0.0
	for i := range len(words) - 1 {
		gap := span{words[i].to, words[i+1].from}.seconds()
		h.longStop = max(h.longStop, gap)
		if gap > stop {
			silent += gap - stop
		}
	}
	h.speech, h.stops = all-silent, silent/all
}

// distorted reports sound that was too loud when it was recorded. Its peaks were
// cut off, so many of them have the same height; in clean speech hardly two do.
// It still works when the sound was made quieter afterwards, or saved as MP3.
func distorted(pcm []float32, rate int) bool {
	const (
		skip  = 0.5  // peaks per second that may be higher, because MP3 changes them a little
		alike = 0.95 // of the height
		many  = 2.5  // per second; clean speech stays below 1.5
	)
	var peaks []float32
	for part := range slices.Chunk(pcm, max(1, rate/100)) {
		peaks = append(peaks, sound.Peak(part))
	}
	slices.SortFunc(peaks, func(a, b float32) int { return cmp.Compare(b, a) })
	seconds := float64(len(pcm)) / float64(rate)
	first := int(skip * seconds)
	same, full := 0, 0
	for i, p := range peaks {
		if i >= first && p > alike*peaks[first] {
			same++
		}
		if p >= 0.999 {
			full++
		}
	}
	return float64(max(same, full)) > many*seconds
}

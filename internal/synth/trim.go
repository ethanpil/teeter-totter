package synth

const (
	// quiet is the level (-54 dBFS) below which sound counts as silence. Models
	// hiss a little between words.
	quiet = 0.002
	// Silence left around a section: enough for soft beginnings and for the
	// room to fade out.
	leadIn  = 0.04
	tailOut = 0.12
	// fade avoids a click where a section begins and ends.
	fade = 0.005
)

// trimmer shortens the silence at both ends of a section and fades its edges,
// while the sound is still arriving. It holds back quiet samples until it knows
// that louder ones follow.
type trimmer struct {
	out        func([]float32)
	keep       bool // leave the silence alone
	lead, tail int  // samples of silence to leave
	fade       int  // samples

	held    []float32
	loud    int // held samples up to the last loud one
	started bool
	sent    int
}

func newTrimmer(sampleRate int, keepSilence bool, out func([]float32)) *trimmer {
	samples := func(secs float64) int { return int(secs * float64(sampleRate)) }
	return &trimmer{out: out, keep: keepSilence, lead: samples(leadIn), tail: samples(tailOut), fade: samples(fade)}
}

func (t *trimmer) write(pcm []float32) {
	before := len(t.held)
	t.held = append(t.held, pcm...)
	first, last := 0, len(pcm)-1
	if !t.keep {
		first, last = loudRange(pcm)
	}
	if last < 0 {
		if !t.started {
			t.drop(len(t.held) - t.lead)
		}
		return
	}
	t.loud = before + last + 1
	if !t.started {
		t.started = true
		if !t.keep {
			t.drop(before + first - t.lead)
		}
	}
	t.release(min(t.loud, len(t.held)-t.fade))
}

// loudRange returns the first and last sample that is not silence, or -1.
func loudRange(pcm []float32) (first, last int) {
	isLoud := func(v float32) bool { return v > quiet || v < -quiet }
	for first < len(pcm) && !isLoud(pcm[first]) {
		first++
	}
	if first == len(pcm) {
		return -1, -1
	}
	for last = len(pcm) - 1; !isLoud(pcm[last]); last-- {
	}
	return first, last
}

// drop forgets n samples at the front.
func (t *trimmer) drop(n int) {
	if n > 0 {
		t.held = t.held[:copy(t.held, t.held[n:])]
		t.loud = max(0, t.loud-n)
	}
}

// release passes n samples on, fading in the first ones of the section.
func (t *trimmer) release(n int) {
	if n <= 0 {
		return
	}
	pcm := t.held[:n]
	for i := 0; i < n && t.sent+i < t.fade; i++ {
		pcm[i] *= float32(t.sent+i) / float32(t.fade)
	}
	t.sent += n
	t.out(pcm)
	t.drop(n)
}

// finish passes on the end of the section. A section without any sound above
// the silence is left out.
func (t *trimmer) finish() {
	if !t.started {
		return
	}
	n := len(t.held)
	if !t.keep {
		n = min(n, t.loud+t.tail)
	}
	for i := range min(n, t.fade) {
		t.held[n-1-i] *= float32(i) / float32(t.fade)
	}
	t.release(n)
}

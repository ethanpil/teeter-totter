package core

// Values of the cloned voices that cross to the screen.

// ClonedVoice is a voice made from a recording. It works in every model that
// can clone, because the recording itself is kept.
type ClonedVoice struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Language string  `json:"language"` // spoken in the recording, e.g. "en"
	Created  int64   `json:"created"`  // unix ms
	Seconds  float64 `json:"seconds"`
	URL      string  `json:"url"`     // the recording as the models hear it
	Level    bool    `json:"level"`   // loudness was evened out
	Agreed   int64   `json:"agreed"`  // when the person confirmed that they may use the voice, unix ms
	Missing  bool    `json:"missing"` // the recording is gone
}

// Take is one recording that is not a voice yet. Takes are kept until the
// person makes a voice of one, or discards them.
type Take struct {
	ID       string      `json:"id"`
	Source   string      `json:"source"`   // name of the opened file, "" when recorded here
	Language string      `json:"language"` // of the text that was read aloud, "" = unknown
	Created  int64       `json:"created"`  // unix ms
	Seconds  float64     `json:"seconds"`
	URL      string      `json:"url"`      // the recording as it was made
	Findings []TakeCheck `json:"findings"` // worst first; empty = nothing found
	Usable   bool        `json:"usable"`   // false when a finding makes cloning pointless
	Peaks    []float64   `json:"peaks"`    // 0..1, for drawing the waveform
}

// TakeCheck is one thing noticed about a recording.
type TakeCheck struct {
	Kind     string `json:"kind"`     // "short", "long", "quiet", "loud", "noise", "cut", "silence", "gaps"
	Severity string `json:"severity"` // as in Issue
	Message  string `json:"message"`  // what is wrong and what to do about it
}

// ReadingScript is a text to read aloud for a recording.
type ReadingScript struct {
	Language string  `json:"language"`
	Name     string  `json:"name"` // name of the language
	Text     string  `json:"text"`
	Seconds  float64 `json:"seconds"` // at an ordinary pace
}

type Microphone struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Default bool   `json:"default"`
}

// Microphones says what can be recorded from. Access is "granted", "denied",
// "ask" or "unknown".
type Microphones struct {
	Access string       `json:"access"`
	List   []Microphone `json:"list"`
}

// RecordingUpdate is the payload of the "recording" event, about ten times a
// second while the microphone is on.
type RecordingUpdate struct {
	Active  bool    `json:"active"`
	Seconds float64 `json:"seconds"`
	Level   float64 `json:"level"`   // 0..1
	Loud    bool    `json:"loud"`    // the sound was too loud for the microphone just now
	Message string  `json:"message"` // why it ended by itself, or ""
}

// NewVoice turns a take into a voice.
type NewVoice struct {
	Take     string `json:"take"`
	Name     string `json:"name"`
	Language string `json:"language"`
	Level    bool   `json:"level"`  // even out the loudness
	Agreed   bool   `json:"agreed"` // the person may use this voice; must be true
}

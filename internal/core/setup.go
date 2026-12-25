package core

import "maps"

// Setup is who speaks and how: a SynthRequest without its text, and without the
// switches that belong to the app. Presets and Compare are made of these.
type Setup struct {
	Model       string             `json:"model"`
	Variant     string             `json:"variant"`
	Language    string             `json:"language"`
	Voice       string             `json:"voice"`
	Speaker     int                `json:"speaker"`
	Blend       []VoiceMix         `json:"blend"`
	Clone       string             `json:"clone"`
	Instruction string             `json:"instruction"`
	Settings    map[string]float64 `json:"settings"`
	Seed        int64              `json:"seed"` // below 0 = pick one
}

// Request returns what is needed to look up the model and the voice.
func (s Setup) Request() SynthRequest {
	return SynthRequest{
		Model: s.Model, Variant: s.Variant, Language: s.Language, Voice: s.Voice, Speaker: s.Speaker, Blend: s.Blend,
		Clone: s.Clone, Instruction: s.Instruction, Settings: maps.Clone(s.Settings), Seed: s.Seed,
	}
}

// Preset is a Setup that was saved under a name.
type Preset struct {
	ID      string `json:"id"` // "" for one that is not saved yet
	Name    string `json:"name"`
	Created int64  `json:"created"` // unix ms
	Changed int64  `json:"changed"`
	// What to show when the model or the voice is gone.
	ModelName string `json:"modelName"`
	VoiceName string `json:"voiceName"`
	Setup     Setup  `json:"setup"`
}

// Presets is everything in the presets folder.
type Presets struct {
	List    []Preset `json:"list"`    // by name
	Damaged []string `json:"damaged"` // ids of files that cannot be read
}

// CompareChoice is one of the clips of a comparison.
type CompareChoice struct {
	Place   int          `json:"place"` // 1 to MaxCompare
	Request SynthRequest `json:"request"`
}

// MaxCompare is how many clips can stand side by side.
const MaxCompare = 4

// Trouble says what stands in the way of a clip, so that the screen can offer
// the right thing to do about it.
type Trouble string

const (
	TroubleModel    Trouble = "model"    // the model is gone or cannot run at all
	TroubleChoice   Trouble = "choice"   // the version, the language or the voice is gone, or they do not go together
	TroubleDescribe Trouble = "describe" // a voice has to be described first
	TroubleMemory   Trouble = "memory"   // too large for this computer
	TroubleDownload Trouble = "download"
	TroubleText     Trouble = "text" // there is nothing to read
)

// Outlook is what can be said about a clip before it is made.
type Outlook struct {
	Trouble      Trouble `json:"trouble"` // "" = it can be made
	Problem      string  `json:"problem"` // the same as a sentence
	MissingBytes int64   `json:"missingBytes"`
	ModelName    string  `json:"modelName"` // "" when unknown
	VoiceName    string  `json:"voiceName"`
	// Sent is the text that the model receives, and Notes say where that differs
	// from what was typed, or what else is worth knowing.
	Sent      string   `json:"sent"`
	Notes     []string `json:"notes"`
	AudioSecs float64  `json:"audioSecs"`
	SpentSecs float64  `json:"spentSecs"` // below 0 = unknown
	Measured  bool     `json:"measured"`  // SpentSecs comes from this computer
}

// Package core holds the types every other package shares: the model
// description format, the engine contract and the values sent to the screen.
// It imports nothing from the rest of the app.
package core

// ModelSpec describes one model. The screen, the downloader and the fit check
// are all driven by it, so a new voice or version of a known engine needs only
// a JSON file. Built-in specs live in /catalog; users can add their own in
// <data folder>/catalog.
type ModelSpec struct {
	ID          string `json:"id"`     // folder name under the models folder: [a-z0-9-]+
	Name        string `json:"name"`   // shown to people
	Engine      string `json:"engine"` // which registered engine runs it
	Order       int    `json:"order"`
	Tagline     string `json:"tagline"`     // facts in a few words, such as "Fast · 8 languages", a tip in the list of models
	Description string `json:"description"` // the same facts, or a sentence, above the controls
	Homepage    string `json:"homepage"`

	Licence      Licence `json:"licence"`
	SampleRate   int     `json:"sampleRate"`
	PreferMirror bool    `json:"preferMirror"` // try our GitHub copy before Hugging Face
	// Threads is how many processor threads to use unless the user chooses, for a
	// model that hardly gains from more; 0 = as many as the app usually takes.
	Threads int `json:"threads,omitempty"`

	Languages       []Language `json:"languages"`
	DefaultLanguage string     `json:"defaultLanguage"`

	Capabilities Capabilities `json:"capabilities"`
	Controls     []Control    `json:"controls"`
	Tags         []Tag        `json:"tags"`
	Tips         []string     `json:"tips"` // advice for users; the screen has no place for it now

	Variants []Variant         `json:"variants"` // at least one
	Voices   []Voice           `json:"voices"`
	Sources  map[string]Source `json:"sources"`
	Files    []File            `json:"files"`

	Chunk   Chunk          `json:"chunk"`
	Options map[string]any `json:"options,omitempty"` // engine-specific constants
	Notice  string         `json:"notice,omitempty"`  // honest warning shown with the model

	Custom bool `json:"custom"` // set by the loader: came from the user's folder
}

type Licence struct {
	Name          string `json:"name"`
	URL           string `json:"url"`
	NonCommercial bool   `json:"nonCommercial"`
	Attribution   string `json:"attribution,omitempty"`
	// Terms, when set, must be shown and accepted before the first download.
	Terms string `json:"terms,omitempty"`
	// Summary says in plain words what Terms ask for, one point each.
	Summary []string `json:"summary,omitempty"`
}

type Language struct {
	Code string `json:"code"` // BCP 47, e.g. "en-US", "fr"
	Name string `json:"name"` // English name
	// Native is what the engine calls it ("a", "en", "cmn"); empty means Code.
	Native string `json:"native,omitempty"`
	// ChunkMax replaces Chunk.Max for a language that needs shorter sections;
	// 0 = the same.
	ChunkMax int `json:"chunkMax,omitempty"`
	// Voice is the voice to start with, for models whose voices speak every
	// language; empty = the voice marked as Default.
	Voice string `json:"voice,omitempty"`
}

type Capabilities struct {
	Cloning      bool `json:"cloning"`
	Instructions bool `json:"instructions"` // free-text style prompt
	VoiceDesign  bool `json:"voiceDesign"`  // the instruction describes the voice itself; required
	Phonemes     bool `json:"phonemes"`     // accepts [word](/ipa/)
	Blend        bool `json:"blend"`        // several voices with weights
	Seed         bool `json:"seed"`         // output varies, and a seed fixes it
	Fixed        bool `json:"fixed"`        // the same text and settings always give the same sound
	Streaming    bool `json:"streaming"`    // emits audio before a section is finished
}

// Control is one slider, switch or dropdown. Every value is a number: a switch
// is 0 or 1, and a select stores the chosen option's value.
type Control struct {
	ID       string   `json:"id"`
	Label    string   `json:"label"`
	Help     string   `json:"help"`
	Type     string   `json:"type"` // "range", "toggle", "select"
	Min      float64  `json:"min"`
	Max      float64  `json:"max"`
	Step     float64  `json:"step"`
	Default  float64  `json:"default"`
	Unit     string   `json:"unit,omitempty"`
	Options  []Option `json:"options,omitempty"`
	Advanced bool     `json:"advanced"`
	// Shared names a setting that carries over between models. Only "speed"
	// exists: 1 is normal, 2 is twice as fast. Engines convert it themselves.
	Shared string `json:"shared,omitempty"`
}

type Option struct {
	Value float64 `json:"value"`
	Label string  `json:"label"`
}

// Tag is a sound the model can make mid-sentence. People type the common form
// [id]; the app writes Text for the model.
type Tag struct {
	ID     string `json:"id"`   // "laugh"
	Text   string `json:"text"` // "<laugh>"
	Label  string `json:"label"`
	Tip    string `json:"tip"`
	Tested bool   `json:"tested"` // changed the audio in our automatic tests
}

type Variant struct {
	ID           string  `json:"id"` // "full", "small"
	Label        string  `json:"label"`
	Help         string  `json:"help"`
	PeakMemoryMB int     `json:"peakMemoryMB"` // published or measured by us; an estimate elsewhere
	RTF          float64 `json:"rtf"`          // time to generate / audio length on our test machine
	Recommended  bool    `json:"recommended"`
	// Languages names the only languages that have this variant; empty = all.
	Languages []string `json:"languages,omitempty"`
	// Needs names features of a processor, as in Machine.Features. A computer
	// without any of them can use the variant, but much more slowly than RTF says.
	// Empty = every processor will do.
	Needs []string `json:"needs,omitempty"`
	// VoiceDesign is Capabilities.VoiceDesign for one variant only. It has no
	// ready-made voices then, whatever the others have.
	VoiceDesign bool `json:"voiceDesign,omitempty"`
	// Defaults replaces the defaults of controls for this variant.
	Defaults map[string]float64 `json:"defaults,omitempty"`
}

type Voice struct {
	ID            string             `json:"id"`
	Name          string             `json:"name"`
	Languages     []string           `json:"languages"` // empty = every language of the model
	Gender        string             `json:"gender"`    // "female", "male" or ""
	Description   string             `json:"description,omitempty"`
	Quality       string             `json:"quality,omitempty"`
	Licence       string             `json:"licence,omitempty"` // when it differs from the model's
	LicenceURL    string             `json:"licenceUrl,omitempty"`
	NonCommercial bool               `json:"nonCommercial"`
	LicenceUnsure bool               `json:"licenceUnsure"` // the source does not say clearly
	Default       bool               `json:"default"`       // first choice for its language
	Featured      bool               `json:"featured"`
	SampleRate    int                `json:"sampleRate,omitempty"`
	Speakers      []Speaker          `json:"speakers,omitempty"` // the first one is the default
	Defaults      map[string]float64 `json:"defaults,omitempty"` // control defaults for this voice
	// PeakMemoryMB and RTF replace the variant's figures for a voice that is
	// much heavier or lighter than the others; 0 = same as the variant.
	PeakMemoryMB int            `json:"peakMemoryMB,omitempty"`
	RTF          float64        `json:"rtf,omitempty"`
	SampleURL    string         `json:"sampleUrl,omitempty"`
	Options      map[string]any `json:"options,omitempty"`
}

type Speaker struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// Source is a pinned Hugging Face repository.
type Source struct {
	Repo     string `json:"repo"`
	Revision string `json:"revision"` // full commit id, never a branch
}

// File is one download. Empty filters mean "always needed": a file is needed
// when every non-empty filter contains the current choice.
type File struct {
	Path   string `json:"path"` // where it is saved, relative to the model's folder
	Bytes  int64  `json:"bytes"`
	SHA256 string `json:"sha256"`

	Source string   `json:"source,omitempty"` // key of ModelSpec.Sources
	Remote string   `json:"remote,omitempty"` // path in the repository; empty = Path
	Mirror string   `json:"mirror,omitempty"` // asset name in our models release
	URLs   []string `json:"urls,omitempty"`   // any other https addresses

	Variants  []string `json:"variants,omitempty"`
	Languages []string `json:"languages,omitempty"`
	Voices    []string `json:"voices,omitempty"`
	// Cloning marks a file that only cloned voices need.
	Cloning bool `json:"cloning,omitempty"`
}

// Chunk tells the splitter how much text the model likes at once, in characters.
type Chunk struct {
	Target int     `json:"target"`
	Max    int     `json:"max"`
	Gap    float64 `json:"gap"` // seconds of silence the app adds between sections
}

// Choice is what a person picked; it decides which files are needed.
type Choice struct {
	Variant  string `json:"variant"`
	Language string `json:"language"`
	Voice    string `json:"voice"`
	Cloning  bool   `json:"cloning,omitempty"` // a cloned voice; Voice is then empty
}

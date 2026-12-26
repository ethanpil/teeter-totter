package core

// Values that cross to the screen. Keep them plain: the TypeScript types are
// generated from these.

// SynthRequest is everything needed to make one clip. It is stored with the
// clip, so a clip can always be made again.
type SynthRequest struct {
	Model       string             `json:"model"`
	Variant     string             `json:"variant"`
	Language    string             `json:"language"`
	Voice       string             `json:"voice"`
	Speaker     int                `json:"speaker"`
	Blend       []VoiceMix         `json:"blend"`
	Clone       string             `json:"clone"` // id of a cloned voice
	Text        string             `json:"text"`
	Instruction string             `json:"instruction"`
	Settings    map[string]float64 `json:"settings"`
	Seed        int64              `json:"seed"` // below 0 = pick one
	Tidy        bool               `json:"tidy"`
	KeepTags    bool               `json:"keepTags"` // hand typed tags over as text instead of converting them
	Filename    string             `json:"filename"` // blank = automatic
	Format      string             `json:"format"`   // "mp3" or "wav"
	Autoplay    bool               `json:"autoplay"`
}

type JobState string

const (
	JobQueued    JobState = "queued"
	JobLoading   JobState = "loading"
	JobRunning   JobState = "running"
	JobDone      JobState = "done"
	JobCancelled JobState = "cancelled"
	JobFailed    JobState = "failed"
)

// JobUpdate is the payload of the "job" event.
type JobUpdate struct {
	ID         string    `json:"id"`
	Group      string    `json:"group"` // compare run id, or ""
	Place      int       `json:"place"` // in the comparison, from 1
	Model      string    `json:"model"`
	Redo       bool      `json:"redo"` // replaces one part of a clip instead of making a new one
	State      JobState  `json:"state"`
	Section    int       `json:"section"` // sections finished
	Sections   int       `json:"sections"`
	Percent    float64   `json:"percent"`
	AudioSecs  float64   `json:"audioSecs"`  // sound made so far
	SpentSecs  float64   `json:"spentSecs"`  // working time so far
	RemainSecs float64   `json:"remainSecs"` // below 0 = unknown
	Message    string    `json:"message"`
	Error      string    `json:"error"`
	Clip       *Clip     `json:"clip"` // when done, or cancelled with finished parts
	Trace      *JobTrace `json:"trace"`
}

// JobTrace fills the Debug tab.
type JobTrace struct {
	Sections    []SectionTrace `json:"sections"`
	LoadSecs    float64        `json:"loadSecs"`
	FirstSound  float64        `json:"firstSound"` // seconds from start of the first section
	PeakMemory  int64          `json:"peakMemory"` // bytes, without what the app used before it loaded the model
	Threads     int            `json:"threads"`
	Settings    string         `json:"settings"` // readable list of what was passed
	ErrorDetail string         `json:"errorDetail"`
	Unchanged   bool           `json:"unchanged,omitempty"` // a part made again sounds exactly as before
}

type SectionTrace struct {
	Trace
	Source    string  `json:"source"`
	AudioSecs float64 `json:"audioSecs"`
	SpentSecs float64 `json:"spentSecs"` // without PrepareSecs
}

// Clip is one finished file in the history folder.
type Clip struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"` // file name without folder
	Path       string       `json:"path"`
	URL        string       `json:"url"`
	Created    int64        `json:"created"` // unix ms
	Seconds    float64      `json:"seconds"`
	Bytes      int64        `json:"bytes"`
	SpentSecs  float64      `json:"spentSecs"`
	RTF        float64      `json:"rtf"`
	PeakMemory int64        `json:"peakMemory"`
	ModelName  string       `json:"modelName"`
	VoiceName  string       `json:"voiceName"`
	Group      string       `json:"group,omitempty"` // the comparison it belongs to
	Place      int          `json:"place,omitempty"` // in the comparison, from 1
	Partial    bool         `json:"partial"`         // cancelled before the end
	Missing    bool         `json:"missing"`         // the file was moved or deleted outside the app
	Request    SynthRequest `json:"request"`
	Sections   []Section    `json:"sections"`
	Trace      *JobTrace    `json:"trace,omitempty"`
}

type Section struct {
	Text    string  `json:"text"`
	Start   float64 `json:"start"` // seconds into the clip
	Seconds float64 `json:"seconds"`
	Seed    int64   `json:"seed"`
	CanRedo bool    `json:"canRedo"`
	// Incomplete says that words may be missing, see Trace.
	Incomplete bool `json:"incomplete,omitempty"`
}

// Issue is one finding of the text check. Positions are UTF-16 offsets, which
// is what the editor counts in.
type Issue struct {
	Kind     string `json:"kind"`     // "tag", "character", "language", "pronunciation", "awkward", "length"
	Severity string `json:"severity"` // "info", "warning", "error"
	Message  string `json:"message"`
	Start    int    `json:"start"`
	End      int    `json:"end"`
	Fix      string `json:"fix"`     // button text, or ""
	Replace  string `json:"replace"` // what the fix puts there
	Count    int    `json:"count"`   // same finding this many times; Start/End is the first
	More     []Edit `json:"more"`    // the other places (a limited number), so a fix can cover them all
	OfModel  bool   `json:"-"`       // it is about what this model or voice can do, not about the text alone
}

// Edit is another place where an Issue occurs, with what its fix puts there.
// Apply edits from the last to the first, so positions stay right.
type Edit struct {
	Start   int    `json:"start"`
	End     int    `json:"end"`
	Replace string `json:"replace"`
}

type CheckResult struct {
	Issues    []Issue `json:"issues"`
	Preview   string  `json:"preview"` // what the model receives
	Sections  int     `json:"sections"`
	AudioSecs float64 `json:"audioSecs"`
	SpentSecs float64 `json:"spentSecs"` // below 0 = unknown
	Measured  bool    `json:"measured"`  // SpentSecs comes from this computer
	FileBytes int64   `json:"fileBytes"`
	WorkBytes int64   `json:"workBytes"` // file plus kept section audio
	FreeBytes int64   `json:"freeBytes"`
	Fits      bool    `json:"fits"`
}

// Fit says how a model will do on this computer.
type Fit struct {
	Level      string `json:"level"` // "good", "slow", "busy", "blocked"
	Message    string `json:"message"`
	Suggestion string `json:"suggestion"` // id of a model that fits, when blocked
	NeedBytes  int64  `json:"needBytes"`
	Measured   bool   `json:"measured"`
}

type Measurement struct {
	RTF        float64 `json:"rtf"`
	PeakMemory int64   `json:"peakMemory"` // bytes added by the model
	LoadSecs   float64 `json:"loadSecs"`
	FirstSound float64 `json:"firstSound"`
	When       int64   `json:"when"`
}

type Machine struct {
	CPU            string   `json:"cpu"`
	Cores          int      `json:"cores"`
	Threads        int      `json:"threads"`
	Features       []string `json:"features"`
	TotalMemory    int64    `json:"totalMemory"`
	FreeMemory     int64    `json:"freeMemory"`
	OS             string   `json:"os"`
	Arch           string   `json:"arch"`
	DefaultThreads int      `json:"defaultThreads"`
}

// ModelStatus is a spec plus everything known about it on this computer.
type ModelStatus struct {
	Spec          ModelSpec              `json:"spec"`
	Fit           map[string]Fit         `json:"fit"`         // by variant
	Measured      map[string]Measurement `json:"measured"`    // by variant, or variant/voice for a voice with figures of its own
	BestVariant   string                 `json:"bestVariant"` // recommended here
	Installed     []string               `json:"installed"`   // File.Path of every verified file
	Partial       map[string]int64       `json:"partial"`     // bytes that an interrupted download already has, by File.Path
	DiskBytes     int64                  `json:"diskBytes"`   // used by downloads
	Bundled       bool                   `json:"bundled"`     // comes with the app
	TermsAccepted bool                   `json:"termsAccepted"`
	Loaded        bool                   `json:"loaded"`
	Problem       string                 `json:"problem"` // why it cannot be used at all, or ""
	// TagNames are all ways to write a tag that the model turns into a sound, in
	// small letters and with spaces between words: "laugh", "laughs", "clear throat".
	TagNames []string `json:"tagNames"`
}

// DownloadUpdate is the payload of the "download" event.
type DownloadUpdate struct {
	Model  string  `json:"model"`
	Choice Choice  `json:"choice"`
	State  string  `json:"state"` // "running", "waiting" (nothing arrives, it goes on trying), "verifying", "done", "cancelled", "failed"
	Done   int64   `json:"done"`
	Total  int64   `json:"total"`
	Rate   float64 `json:"rate"` // bytes per second
	File   string  `json:"file"`
	Error  string  `json:"error"`
}

// Ended reports whether this is the last update of a download.
func (u DownloadUpdate) Ended() bool {
	return u.State == "done" || u.State == "cancelled" || u.State == "failed"
}

type Settings struct {
	Theme             string          `json:"theme"` // "auto", "light", "dark"
	ModelsDir         string          `json:"modelsDir"`
	HistoryDir        string          `json:"historyDir"`
	Format            string          `json:"format"`
	MP3Bitrate        int             `json:"mp3Bitrate"`
	Tidy              bool            `json:"tidy"`
	KeepTags          bool            `json:"keepTags"`
	Autoplay          bool            `json:"autoplay"`
	Threads           int             `json:"threads"` // 0 = automatic
	CheckUpdates      bool            `json:"checkUpdates"`
	HideNonCommercial bool            `json:"hideNonCommercial"`
	KeepSections      bool            `json:"keepSections"` // needed to redo one section later
	KeepSilence       bool            `json:"keepSilence"`  // do not shorten the silence around each section
	NoGaps            bool            `json:"noGaps"`       // no silence between sections, apart from typed pauses
	Pronunciations    []Pronunciation `json:"pronunciations"`
	AcceptedTerms     []string        `json:"acceptedTerms"`
	FirstRunDone      bool            `json:"firstRunDone"`
	DebugTab          bool            `json:"debugTab"` // show what only testers need: how a clip was made, and the person's own model files
}

// Pronunciation is one line of the personal word list.
type Pronunciation struct {
	Word     string `json:"word"`
	Say      string `json:"say"`      // respelling, works with every model
	IPA      string `json:"ipa"`      // optional, for models that take phonemes
	Language string `json:"language"` // "" = every language
}

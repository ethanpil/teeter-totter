package text

import (
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// commonTags are sounds and styles that at least one speech model knows. They
// count as tags with every model, so they are left out rather than read aloud
// when the current model cannot make them.
var commonTags = []string{
	"laugh", "chuckle", "giggle", "sigh", "breath", "inhale", "exhale", "cough", "clear throat", "gasp",
	"groan", "moan", "sniff", "sniffle", "shush", "yawn", "sneeze", "cry", "sob", "scream", "hum", "whistle",
	"whisper", "shout", "singing", "angry", "happy", "sad", "excited", "surprised", "fear", "sarcastic",
	"dramatic", "narration", "advertisement",
}

// tagSpellings maps other ways people write a tag.
var tagSpellings = map[string]string{
	"laughs": "laugh", "laughing": "laugh", "laughter": "laugh", "lol": "laugh",
	"chuckles": "chuckle", "chuckling": "chuckle",
	"giggles": "giggle", "giggling": "giggle",
	"sighs": "sigh", "sighing": "sigh",
	"breathe": "breath", "breathes": "breath", "breathing": "breath", "breaths": "breath",
	"inhales": "inhale", "exhales": "exhale",
	"coughs": "cough", "coughing": "cough",
	"clears throat": "clear throat", "clearing throat": "clear throat", "clear throats": "clear throat",
	"gasps": "gasp", "gasping": "gasp",
	"groans": "groan", "groaning": "groan", "moans": "moan",
	"sniffs": "sniff", "sniffles": "sniffle",
	"shushes": "shush", "shh": "shush",
	"yawns": "yawn", "yawning": "yawn", "sneezes": "sneeze", "sneezing": "sneeze",
	"cries": "cry", "crying": "cry", "sobs": "sob", "sobbing": "sob",
	"screams": "scream", "screaming": "scream", "hums": "hum", "humming": "hum",
	"whistles": "whistle", "whistling": "whistle",
	"whispers": "whisper", "whispering": "whisper", "whispered": "whisper",
	"shouts": "shout", "shouting": "shout", "sing": "singing", "sings": "singing",
	"surprise": "surprised", "anger": "angry", "fearful": "fear", "scared": "fear",
}

// tagStandIns lists what may take a sound's place, best first.
var tagStandIns = map[string][]string{
	"laugh":        {"chuckle", "giggle"},
	"chuckle":      {"laugh", "giggle"},
	"giggle":       {"chuckle", "laugh"},
	"sigh":         {"exhale", "breath"},
	"exhale":       {"breath", "sigh"},
	"inhale":       {"breath"},
	"breath":       {"inhale", "exhale"},
	"cough":        {"clear throat"},
	"clear throat": {"cough"},
	"groan":        {"moan"},
	"moan":         {"groan"},
	"sniff":        {"sniffle"},
	"sniffle":      {"sniff"},
	"cry":          {"sob"},
	"sob":          {"cry"},
}

// tagSet recognises tags by their written name and gives back their id.
type tagSet struct {
	ids map[string]string // tagKey -> id
}

func newTagSet(ids []string) tagSet {
	s := tagSet{ids: make(map[string]string, len(ids)+len(tagSpellings))}
	for _, id := range ids {
		s.ids[tagKey(id)] = id
	}
	for other, id := range tagSpellings {
		if _, taken := s.ids[other]; taken {
			continue
		}
		if known, ok := s.ids[id]; ok {
			s.ids[other] = known
		}
	}
	return s
}

func (s tagSet) find(name string) (string, bool) {
	if name == "" || len(name) > 30 {
		return "", false
	}
	id, ok := s.ids[tagKey(name)]
	return id, ok
}

var tagSpaces = strings.NewReplacer("_", " ", "-", " ")

func tagKey(name string) string {
	return strings.Join(strings.Fields(tagSpaces.Replace(strings.ToLower(name))), " ")
}

// tagMark is how a person writes a tag: "[clear throat]" for clear_throat.
func tagMark(id string) string { return "[" + tagKey(id) + "]" }

// KnownTags lists every id that Parse should treat as a tag for this model.
func KnownTags(spec *core.ModelSpec) []string {
	ids := slices.Clone(commonTags)
	if spec == nil {
		return ids
	}
	for _, t := range spec.Tags {
		if i := slices.IndexFunc(ids, func(id string) bool { return tagKey(id) == tagKey(t.ID) }); i >= 0 {
			ids[i] = t.ID
		} else {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

// TagNames lists every way to write a tag that this model makes a sound for.
func TagNames(spec *core.ModelSpec) []string {
	var names []string
	for name, id := range newTagSet(KnownTags(spec)).ids {
		if tag, _ := modelTag(spec, id); tag != nil {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// modelTag finds what the model makes for a tag. exact is false when another
// sound stands in for it, which must be one that works; nil means the model has
// nothing suitable.
func modelTag(spec *core.ModelSpec, id string) (tag *core.Tag, exact bool) {
	if spec == nil {
		return nil, false
	}
	find := func(id string) *core.Tag {
		key := tagKey(id)
		for i := range spec.Tags {
			if tagKey(spec.Tags[i].ID) == key {
				return &spec.Tags[i]
			}
		}
		return nil
	}
	if t := find(id); t != nil {
		return t, true
	}
	for _, other := range tagStandIns[tagKey(id)] {
		if t := find(other); t != nil && t.Tested {
			return t, false
		}
	}
	return nil, false
}

// closestTag suggests the tag a misspelled name was meant to be, or "".
func closestTag(name string, candidates []string) string {
	key := tagKey(name)
	if n := len(key); n < 3 || n > 20 {
		return ""
	}
	best, bestDistance := "", 3
	for _, id := range candidates {
		c := tagKey(id)
		allowed := 1
		if len(c) >= 6 {
			allowed = 2
		}
		if d := editDistance(key, c); d <= allowed && d < bestDistance {
			best, bestDistance = id, d
		}
	}
	return best
}

// editDistance counts the letters to add, drop, change or swap with a
// neighbour to get from a to b.
func editDistance(a, b string) int {
	s, t := []rune(a), []rune(b)
	var before []int
	row := make([]int, len(t)+1)
	for j := range row {
		row[j] = j
	}
	for i := 1; i <= len(s); i++ {
		next := make([]int, len(t)+1)
		next[0] = i
		for j := 1; j <= len(t); j++ {
			cost := 1
			if s[i-1] == t[j-1] {
				cost = 0
			}
			next[j] = min(row[j]+1, next[j-1]+1, row[j-1]+cost)
			if i > 1 && j > 1 && s[i-1] == t[j-2] && s[i-2] == t[j-1] {
				next[j] = min(next[j], before[j-2]+1)
			}
		}
		before, row = row, next
	}
	return row[len(t)]
}

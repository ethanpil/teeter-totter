// Package fit answers "will it run on this computer, and how fast": the memory
// rule, the speed warning, and time estimates that get better with use.
package fit

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const (
	mb = 1 << 20
	gb = 1 << 30

	// systemMemory is left to the operating system and other programs.
	systemMemory = 2 * gb
	// tolerance covers memory that the computer keeps for itself: one sold with
	// 4 GB reports about 3.8.
	tolerance = 0.10
	// clearlyFaster is how much a variant must win by before it replaces the
	// recommended one.
	clearlyFaster = 0.85
)

// Levels of core.Fit, from best to worst.
const (
	Good    = "good"
	Slow    = "slow"
	Busy    = "busy"
	Blocked = "blocked"
)

// figures are the best numbers known for a variant with a voice.
type figures struct {
	peak         int64 // bytes the model adds
	peakMeasured bool
	rtf          float64 // 0 = unknown
	rtfMeasured  bool
}

// Check judges one variant with one voice; voice may be empty. held is the
// memory of a loaded model, which the app would give back first.
func (c *Checker) Check(spec *core.ModelSpec, variant, voice string, held int64) (core.Fit, error) {
	m, err := c.Machine()
	if err != nil {
		return core.Fit{}, err
	}
	return judge(m, c.figures(spec, variant, voice), held), nil
}

// Model judges every variant of a model and names the best one for this
// computer. all is searched for a replacement when the model does not fit.
func (c *Checker) Model(spec *core.ModelSpec, all []*core.ModelSpec, held int64) (fits map[string]core.Fit, best string, err error) {
	m, err := c.Machine()
	if err != nil {
		return nil, "", err
	}
	fits = map[string]core.Fit{}
	for _, v := range spec.Variants {
		fits[v.ID] = judge(m, c.figures(spec, v.ID, ""), held)
	}
	best = c.best(spec, fits)
	for id, f := range fits {
		switch {
		case f.Level == Blocked:
			fits[id] = c.suggest(m, spec, best, fits, all, f)
		case f.Level == Good && !spec.Variant(id).Suits(c.features) && c.figures(spec, id, "").rtf == 0:
			fits[id] = c.unsuited(spec, best, f)
		}
	}
	return fits, best, nil
}

func judge(m core.Machine, f figures, held int64) core.Fit {
	out := core.Fit{Level: Good, NeedBytes: f.peak + systemMemory, Measured: f.peakMeasured && f.rtfMeasured}
	switch {
	case !fitsTotal(m, f.peak):
		out.Level = Blocked
		out.Message = fmt.Sprintf("Needs a computer with about %s of memory. This one has %s.", memory(out.NeedBytes), memory(m.TotalMemory))
	case usableMemory(m)+held < f.peak:
		out.Level = Busy
		out.Message = fmt.Sprintf("Needs %s of free memory, but only %s is free right now. Close some apps and try again.", memory(f.peak), memory(m.FreeMemory+held))
	case f.rtf > 1:
		out.Level = Slow
		out.Message = fmt.Sprintf("Slow on this computer: one minute of speech takes about %s to make.", duration(60*f.rtf))
		if !f.rtfMeasured {
			out.Message = fmt.Sprintf("Probably slow: one minute of speech takes an estimated %s to make.", duration(60*f.rtf))
		}
	}
	return out
}

func fitsTotal(m core.Machine, peak int64) bool {
	return float64(peak+systemMemory) <= float64(m.TotalMemory)*(1+tolerance)
}

// usableMemory returns the memory that can be used without trouble. The figure
// macOS gives leaves out memory it can compress or drop, so it is raised there.
func usableMemory(m core.Machine) int64 {
	if m.OS == "darwin" {
		return m.FreeMemory + m.TotalMemory/8
	}
	return m.FreeMemory
}

// best picks the recommended variant, unless it does not fit or suit the
// processor, or tests on this computer show that another one is clearly faster.
func (c *Checker) best(spec *core.ModelSpec, fits map[string]core.Fit) string {
	var usable []core.Variant
	for _, v := range spec.Variants {
		if fits[v.ID].Level != Blocked {
			usable = append(usable, v)
		}
	}
	if len(usable) == 0 {
		usable = spec.Variants
	}
	if suited := slices.DeleteFunc(slices.Clone(usable), func(v core.Variant) bool { return !v.Suits(c.features) }); len(suited) > 0 {
		usable = suited
	}
	recommended := slices.IndexFunc(usable, func(v core.Variant) bool { return v.Recommended })
	pick := usable[max(recommended, 0)]
	for _, v := range usable {
		now, other := c.figures(spec, pick.ID, ""), c.figures(spec, v.ID, "")
		if now.rtf <= 0 || other.rtf <= 0 || now.rtfMeasured != other.rtfMeasured {
			continue // not comparable
		}
		if spec.DesignsVoice(v.ID) != spec.DesignsVoice(pick.ID) {
			continue // they do different things
		}
		if recommended >= 0 && !now.rtfMeasured {
			continue // published figures are no reason to leave the recommendation
		}
		if other.rtf < now.rtf*clearlyFaster {
			pick = v
		}
	}
	return pick.ID
}

// unsuited warns about a variant that is made for other processors.
func (c *Checker) unsuited(spec *core.ModelSpec, best string, f core.Fit) core.Fit {
	f.Level = Slow
	f.Message = "Slow on this computer, because this version is made for newer processors."
	if v := spec.Variant(best); v.Suits(c.features) {
		f.Suggestion = spec.ID
		f.Message += fmt.Sprintf(" The version %q is faster here.", v.Label)
	}
	return f
}

// suggest adds what to use instead of a variant that does not fit.
func (c *Checker) suggest(m core.Machine, spec *core.ModelSpec, best string, fits map[string]core.Fit, all []*core.ModelSpec, f core.Fit) core.Fit {
	if fits[best].Level != Blocked {
		f.Suggestion = spec.ID
		f.Message += fmt.Sprintf(" The version %q fits.", spec.Variant(best).Label)
		return f
	}
	if other := c.replacement(m, spec, all); other != nil {
		f.Suggestion = other.ID
		f.Message += fmt.Sprintf(" %s fits.", other.Name)
	}
	return f
}

// replacement returns the first model that fits and speaks the same language,
// or else the first that fits.
func (c *Checker) replacement(m core.Machine, spec *core.ModelSpec, all []*core.ModelSpec) *core.ModelSpec {
	var first *core.ModelSpec
	for _, other := range all {
		if other.ID == spec.ID || !c.anyVariantFits(m, other) {
			continue
		}
		if speaks(other, spec.DefaultLanguage) {
			return other
		}
		if first == nil {
			first = other
		}
	}
	return first
}

func (c *Checker) anyVariantFits(m core.Machine, spec *core.ModelSpec) bool {
	for _, v := range spec.Variants {
		if fitsTotal(m, c.figures(spec, v.ID, "").peak) {
			return true
		}
	}
	return false
}

func speaks(spec *core.ModelSpec, language string) bool {
	want, _, _ := strings.Cut(language, "-")
	for _, l := range spec.Languages {
		if have, _, _ := strings.Cut(l.Code, "-"); have == want {
			return true
		}
	}
	return false
}

// memory writes an amount of RAM the way computers are sold: 4 GB is 4 x 1024^3.
func memory(bytes int64) string {
	bytes = max(bytes, 0)
	if bytes < gb {
		return fmt.Sprintf("%.0f MB", float64(bytes)/mb)
	}
	return strings.Replace(fmt.Sprintf("%.1f GB", float64(bytes)/gb), ".0 ", " ", 1)
}

func duration(secs float64) string {
	if secs < 90 {
		return fmt.Sprintf("%.0f seconds", secs)
	}
	minutes := math.Round(secs/30) / 2
	return strings.Replace(fmt.Sprintf("%.1f minutes", minutes), ".0 ", " ", 1)
}

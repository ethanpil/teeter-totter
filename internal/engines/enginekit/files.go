package enginekit

import (
	"fmt"
	"path"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// OnlyFile returns where the one file is whose name matches a pattern, among
// those that the choice needs. Versions and languages of a model often keep
// files of the same kind under different names or in different folders.
func OnlyFile(o core.LoadOptions, pattern string) (string, error) {
	var found []string
	for _, f := range o.Spec.Needed(o.Choice) {
		ok, err := path.Match(pattern, path.Base(f.Path))
		if err != nil {
			return "", err
		}
		if ok {
			found = append(found, f.Path)
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("%s: want one file %s for %+v, got %q", o.Spec.ID, pattern, o.Choice, found)
	}
	return o.File(found[0])
}

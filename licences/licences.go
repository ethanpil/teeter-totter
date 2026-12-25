// Package licences holds the licence texts of everything in the app. Update them
// with "go run ./scripts/licences".
package licences

import (
	"embed"
	"encoding/json"
	"fmt"
	"strings"
)

//go:embed parts.json native data go web
var files embed.FS

// Group is one table of the overview.
type Group struct {
	Title string `json:"title"`
	Parts []Part `json:"parts"`
}

// Part is one piece of software in the app.
type Part struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Licence string `json:"licence"`
	File    string `json:"file"` // its text, in this folder
	Note    string `json:"note,omitempty"`
}

const intro = `Teeter Totter is free software under the GNU General Public License, version 3. It contains the work of others. This is the list, and the full licence texts follow below it.

Models, and the voices that are downloaded, are not part of the app. Each has its own licence, which the app shows before the download.

The source code of espeak-ng and LAME, and the script that builds them, are published with every release of Teeter Totter.
`

// Text returns a readable overview followed by every licence text.
func Text() (string, error) {
	var groups []Group
	list, err := files.ReadFile("parts.json")
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(list, &groups); err != nil {
		return "", fmt.Errorf("parts.json: %w", err)
	}
	overview, texts := strings.Builder{}, strings.Builder{}
	overview.WriteString(intro)
	for _, g := range groups {
		fmt.Fprintf(&overview, "\n\n%s\n", strings.ToUpper(g.Title))
		for _, p := range g.Parts {
			fmt.Fprintf(&overview, "\n%s\n    Version: %s\n    Licence: %s\n", p.Name, p.Version, p.Licence)
			if p.Note != "" {
				fmt.Fprintf(&overview, "    %s\n", p.Note)
			}
			text, err := files.ReadFile(p.File)
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&texts, "\n\n%s\n%s\n\n%s", strings.Repeat("_", 60), p.Name, text)
		}
	}
	return overview.String() + texts.String(), nil
}

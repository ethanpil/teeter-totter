package download

import (
	"net/url"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/core"
)

const (
	mirrorBase = "https://github.com/ethanpil/teeter-totter/releases/download/models-v1/"
	hubBase    = "https://huggingface.co/"
)

// URLs lists where a file can be fetched, best first: our own copy and Hugging
// Face in the order the model asks for, then any other addresses.
func URLs(spec *core.ModelSpec, f core.File) []string {
	var mirror, hub []string
	if f.Mirror != "" {
		mirror = []string{mirrorBase + url.PathEscape(f.Mirror)}
	}
	if src, ok := spec.Sources[f.Source]; ok {
		remote := f.Remote
		if remote == "" {
			remote = f.Path
		}
		hub = []string{hubBase + src.Repo + "/resolve/" + src.Revision + "/" + escapePath(remote)}
	}
	if spec.PreferMirror {
		return append(append(mirror, hub...), f.URLs...)
	}
	return append(append(hub, mirror...), f.URLs...)
}

func escapePath(p string) string {
	parts := strings.Split(p, "/")
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	return strings.Join(parts, "/")
}

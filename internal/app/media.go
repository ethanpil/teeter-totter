package app

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/ethanpil/teeter-totter/internal/voices"
)

const (
	mediaPath    = "/media/"    // /media/<clip id>/<version>.mp3
	samplesPath  = "/samples/"  // /samples/<file of a tag>
	voicesPath   = "/voices/"   // /voices/<id>.wav, a cloned voice as the models hear it
	takesPath    = "/takes/"    // /takes/<id>.wav or .mp3, a recording as it was made
	previewsPath = "/previews/" // /previews/<id>.wav
)

// Media serves clips, recordings and tag samples to the page and passes
// everything else on. The page names a clip or recording by its id, so script in
// the page cannot read other files.
func (a *App) Media(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if rest, ok := strings.CutPrefix(r.URL.Path, mediaPath); ok {
			id, _, _ := strings.Cut(rest, "/")
			a.serveClip(w, r, id)
		} else if name, ok := strings.CutPrefix(r.URL.Path, samplesPath); ok {
			a.serveSample(w, r, name)
		} else if name, ok := strings.CutPrefix(r.URL.Path, voicesPath); ok {
			serveRecording(w, r, name, a.voices.File)
		} else if name, ok := strings.CutPrefix(r.URL.Path, takesPath); ok {
			serveRecording(w, r, name, a.voices.TakeFile)
		} else if name, ok := strings.CutPrefix(r.URL.Path, previewsPath); ok {
			serveRecording(w, r, name, a.previews.file)
		} else {
			next.ServeHTTP(w, r)
		}
	})
}

func (a *App) serveClip(w http.ResponseWriter, r *http.Request, id string) {
	clip, err := a.library.Get(id)
	if err != nil || clip.Missing {
		http.NotFound(w, r)
		return
	}
	servePath(w, r, clip.Path)
}

func serveRecording(w http.ResponseWriter, r *http.Request, name string, find func(id string) (string, error)) {
	path, err := find(strings.TrimSuffix(name, filepath.Ext(name)))
	if err != nil {
		notServed(w, r, err)
		return
	}
	servePath(w, r, path)
}

func servePath(w http.ResponseWriter, r *http.Request, path string) {
	f, err := os.Open(path)
	if err != nil {
		notServed(w, r, err)
		return
	}
	defer f.Close()
	serveFile(w, r, f)
}

func (a *App) serveSample(w http.ResponseWriter, r *http.Request, name string) {
	if a.samples == "" {
		http.NotFound(w, r)
		return
	}
	root, err := os.OpenRoot(a.samples) // keeps "../" inside
	if err != nil {
		notServed(w, r, err)
		return
	}
	defer root.Close()
	f, err := root.Open(filepath.FromSlash(name))
	if err != nil {
		notServed(w, r, err)
		return
	}
	defer f.Close()
	serveFile(w, r, f)
}

func notServed(w http.ResponseWriter, r *http.Request, err error) {
	if !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, voices.ErrNoVoice) {
		slog.Warn("file not served", "address", r.URL.Path, "error", err)
	}
	http.NotFound(w, r)
}

// maxRange caps one 206 answer. On Windows Wails buffers every response in
// memory before giving it to WebView2, so "bytes=0-" on a long WAV would hold
// the whole file. Media elements ask for the rest by themselves.
const maxRange = 2 << 20

// serveFile answers GET and HEAD with single Range support. It replaces
// http.ServeContent because that can answer 304, which Wails turns into a 500
// on Windows (WebView2 hangs on 304).
func serveFile(w http.ResponseWriter, r *http.Request, f *os.File) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	size := st.Size()
	h := w.Header()
	h.Set("Content-Type", mediaType(f.Name()))
	h.Set("Accept-Ranges", "bytes")
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")

	start, end, status := int64(0), size-1, http.StatusOK
	if asked := r.Header.Get("Range"); asked != "" && size > 0 {
		s, e, ok := parseRange(asked, size)
		if !ok {
			h.Set("Content-Range", fmt.Sprintf("bytes */%d", size))
			http.Error(w, "range not satisfiable", http.StatusRequestedRangeNotSatisfiable)
			return
		}
		start, end, status = s, min(e, s+maxRange-1), http.StatusPartialContent
		h.Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
	}
	h.Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	// An error here means that the page went away: the header is already sent.
	io.Copy(w, io.NewSectionReader(f, start, end-start+1))
}

// parseRange reads "bytes=a-b", "bytes=a-" and "bytes=-n". Several ranges are
// legal HTTP but no media element sends them; the first one is served.
func parseRange(s string, size int64) (start, end int64, ok bool) {
	s, found := strings.CutPrefix(strings.TrimSpace(s), "bytes=")
	if !found {
		return 0, 0, false
	}
	s, _, _ = strings.Cut(s, ",")
	a, b, found := strings.Cut(strings.TrimSpace(s), "-")
	if !found {
		return 0, 0, false
	}
	if a == "" {
		n, err := strconv.ParseInt(b, 10, 64)
		if err != nil || n <= 0 {
			return 0, 0, false
		}
		return max(0, size-n), size - 1, true
	}
	start, err := strconv.ParseInt(a, 10, 64)
	if err != nil || start < 0 || start >= size {
		return 0, 0, false
	}
	end = size - 1
	if b != "" {
		e, err := strconv.ParseInt(b, 10, 64)
		if err != nil || e < start {
			return 0, 0, false
		}
		end = min(e, end)
	}
	return start, end, true
}

func mediaType(name string) string {
	switch ext := strings.ToLower(filepath.Ext(name)); ext {
	case ".wav": // Windows' registry can map this to something else
		return "audio/wav"
	case ".mp3":
		return "audio/mpeg"
	default:
		if t := mime.TypeByExtension(ext); t != "" {
			return t
		}
		return "application/octet-stream"
	}
}

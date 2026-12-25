package app

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/library"
)

func TestMedia(t *testing.T) {
	a, _ := newTestApp(t)
	a.samples = t.TempDir()
	write(t, filepath.Join(a.samples, "piper", "laugh one.mp3"), "ha ha")
	write(t, filepath.Join(filepath.Dir(a.samples), "secret.mp3"), "secret")

	body := make([]byte, maxRange+1000)
	for i := range body {
		body[i] = byte(i * 7)
	}
	id := library.NewID()
	dir, err := a.library.WorkDir(id)
	if err != nil {
		t.Fatal(err)
	}
	part := filepath.Join(dir, "clip.wav")
	if err := os.WriteFile(part, body, 0o600); err != nil {
		t.Fatal(err)
	}
	clip, err := a.library.Add(core.Clip{ID: id}, part, "a.wav")
	if err != nil {
		t.Fatal(err)
	}
	url := withURL(clip).URL

	h := a.Media(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	size := len(body)
	for _, c := range []struct {
		name, method, url, asked string
		status, from, n          int
		contentRange             string
	}{
		{"whole", "GET", url, "", 200, 0, size, ""},
		{"cache buster of the page", "GET", url + "?v=12-3", "", 200, 0, size, ""},
		{"head", "HEAD", url, "", 200, 0, 0, ""},
		{"WebKit asks for two bytes first", "GET", url, "bytes=0-1", 206, 0, 2, "bytes 0-1/2098152"},
		{"open range is capped", "GET", url, "bytes=0-", 206, 0, maxRange, "bytes 0-2097151/2098152"},
		{"rest", "GET", url, "bytes=2097152-", 206, maxRange, 1000, "bytes 2097152-2098151/2098152"},
		{"suffix", "GET", url, "bytes=-10", 206, size - 10, 10, "bytes 2098142-2098151/2098152"},
		{"past the end", "GET", url, "bytes=9999999-", 416, -1, 0, "bytes */2098152"},
		{"backwards", "GET", url, "bytes=5-4", 416, -1, 0, "bytes */2098152"},
		{"unknown clip", "GET", "/media/ffff/1.wav", "", 404, -1, 0, ""},
		{"post", "POST", url, "", 405, -1, 0, ""},
		{"no folder listing", "GET", "/samples/piper", "", 404, -1, 0, ""},
		{"sample outside", "GET", "/samples/../secret.mp3", "", 404, -1, 0, ""},
		{"page", "GET", "/index.html", "", 418, -1, 0, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(c.method, c.url, nil)
			r.Header.Set("If-Modified-Since", "Fri, 01 Jan 2100 00:00:00 GMT") // never answered with 304
			if c.asked != "" {
				r.Header.Set("Range", c.asked)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != c.status || w.Header().Get("Content-Range") != c.contentRange {
				t.Fatalf("got %d %q", w.Code, w.Header().Get("Content-Range"))
			}
			if c.from >= 0 && !bytes.Equal(w.Body.Bytes(), body[c.from:c.from+c.n]) {
				t.Fatalf("wrong body, %d bytes", w.Body.Len())
			}
		})
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/samples/piper/laugh%20one.mp3", nil))
	if w.Code != 200 || w.Body.String() != "ha ha" || w.Header().Get("Content-Type") != "audio/mpeg" {
		t.Error("sample:", w.Code, w.Body, w.Header())
	}
}

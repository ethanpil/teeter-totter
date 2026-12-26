package download

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

var payload = func() []byte {
	b := make([]byte, 300_000)
	for i := range b {
		b[i] = byte(i * i >> 7)
	}
	return b
}()

// site is a test server that records what was asked.
type site struct {
	*httptest.Server
	mu       sync.Mutex
	requests []string // path and range
}

func (s *site) log() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.requests)
}

func serve(t *testing.T, handlers map[string]http.HandlerFunc) *site {
	s := &site{}
	s.Server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.mu.Lock()
		s.requests = append(s.requests, strings.TrimSpace(r.URL.Path+" "+r.Header.Get("Range")))
		s.mu.Unlock()
		h := handlers[r.URL.Path]
		if h == nil {
			http.NotFound(w, r)
			return
		}
		h(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

func good(w http.ResponseWriter, r *http.Request) {
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(payload))
}

// dropAfter sends part of the file with the right length, then cuts the line.
func dropAfter(n int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		w.Write(payload[:n])
		w.(http.Flusher).Flush()
		panic(http.ErrAbortHandler)
	}
}

type bench struct {
	*Manager
	t       *testing.T
	dir     string
	free    uint64
	mu      sync.Mutex
	updates []core.DownloadUpdate
	final   chan core.DownloadUpdate
}

func newBench(t *testing.T, s *site) *bench {
	b := &bench{t: t, dir: t.TempDir(), free: 1 << 40, final: make(chan core.DownloadUpdate, 10)}
	b.Manager = New(func(u core.DownloadUpdate) {
		b.mu.Lock()
		b.updates = append(b.updates, u)
		b.mu.Unlock()
		if u.Ended() {
			b.final <- u
		}
	}, func(string) (uint64, error) { return b.free, nil })
	b.client = s.Client()
	b.client.CheckRedirect = checkRedirect
	b.stall = 2 * time.Second
	b.backoff = func(int) time.Duration { return time.Millisecond }
	t.Cleanup(b.Close)
	return b
}

func (b *bench) path(name string) string { return filepath.Join(b.dir, "modèle", name) }

func (b *bench) item(name string, urls ...string) Item {
	sum := sha256.Sum256(payload)
	return Item{Path: b.path(name), Bytes: int64(len(payload)), SHA256: hex.EncodeToString(sum[:]), URLs: urls}
}

func (b *bench) start(items ...Item) {
	b.t.Helper()
	err := b.Start(Job{
		Model: "m", Choice: core.Choice{Voice: items[0].Path},
		Items: func(context.Context) ([]Item, error) { return items, nil },
		Saved: func(Item) error { return nil },
	})
	if err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) wait() core.DownloadUpdate {
	b.t.Helper()
	select {
	case u := <-b.final:
		return u
	case <-time.After(20 * time.Second):
		b.t.Fatal("no final update")
		return core.DownloadUpdate{}
	}
}

// part leaves a partial file as an earlier run would.
func (b *bench) part(name string, data []byte) {
	os.MkdirAll(filepath.Dir(b.path(name)), 0o755)
	if err := os.WriteFile(b.path(name)+store.PartSuffix, data, 0o600); err != nil {
		b.t.Fatal(err)
	}
}

func (b *bench) complete(name string) bool {
	got, err := os.ReadFile(b.path(name))
	_, partErr := os.Stat(b.path(name) + store.PartSuffix)
	return err == nil && bytes.Equal(got, payload) && os.IsNotExist(partErr)
}

func TestDownloads(t *testing.T) {
	half := len(payload) / 2
	damaged := bytes.Clone(payload)
	damaged[5] ^= 1
	busyOnce := func() http.HandlerFunc {
		var calls atomic.Int32
		return func(w http.ResponseWriter, r *http.Request) {
			if calls.Add(1) == 1 {
				w.Header().Set("Retry-After", "1")
				w.WriteHeader(http.StatusTooManyRequests)
				return
			}
			good(w, r)
		}
	}
	for _, c := range []struct {
		name  string
		first http.HandlerFunc // serves /a; /b always works when it is given
		b     bool
		part  []byte
		want  string // requests
	}{
		{name: "plain", first: good, want: "/a"},
		{name: "resume", first: good, part: payload[:half], want: "/a bytes=150000-"},
		{name: "all bytes there already", first: good, part: payload, want: ""},
		{name: "partial file is bad", first: good, part: damaged[:half], want: "/a bytes=150000-, /a"},
		{name: "partial file is too long", first: good, part: append(bytes.Clone(payload), 1), want: "/a"},
		{name: "server ignores ranges", part: payload[:half], want: "/a bytes=150000-",
			first: func(w http.ResponseWriter, r *http.Request) { w.Write(payload) }},
		{name: "wrong range is not trusted", part: payload[:half], b: true, want: "/a bytes=150000-, /b bytes=150000-",
			first: func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Range", "bytes 0-299999/300000")
				w.WriteHeader(http.StatusPartialContent)
				w.Write(payload)
			}},
		{name: "cut off, other address continues", first: dropAfter(half), b: true, want: "/a, /b bytes=150000-"},
		{name: "cut off, same address continues", want: "/a, /a bytes=150000-",
			first: func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("Range") == "" {
					dropAfter(half)(w, r)
				}
				good(w, r)
			}},
		{name: "damaged content", b: true, want: "/a, /b",
			first: func(w http.ResponseWriter, r *http.Request) { w.Write(damaged) }},
		{name: "login page instead of the file", b: true, want: "/a, /b",
			first: func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "<html>please log in</html>") }},
		{name: "endless answer", b: true, want: "/a, /b",
			first: func(w http.ResponseWriter, r *http.Request) {
				w.(http.Flusher).Flush() // no length
				w.Write(payload)
				w.Write(payload)
			}},
		{name: "missing", first: http.NotFound, b: true, want: "/a, /b"},
		{name: "busy, other address at once", first: busyOnce(), b: true, want: "/a, /b"},
		{name: "busy, wait and ask again", first: busyOnce(), want: "/a, /a"},
		{name: "server error", b: true, want: "/a, /b",
			first: func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadGateway) }},
		{name: "silent server", b: true, want: "/a, /b",
			first: func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() }},
		{name: "redirect to http", b: true, want: "/a, /b",
			first: func(w http.ResponseWriter, r *http.Request) {
				http.Redirect(w, r, "http://"+r.Host+"/b", http.StatusFound)
			}},
		{name: "redirect to https", want: "/a bytes=150000-, /c bytes=150000-", part: payload[:half],
			first: func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/c", http.StatusFound) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := serve(t, map[string]http.HandlerFunc{"/a": c.first, "/b": good, "/c": good})
			b := newBench(t, s)
			if c.part != nil {
				b.part("voix.onnx", c.part)
			}
			urls := []string{s.URL + "/a"}
			if c.b {
				urls = append(urls, s.URL+"/b")
			}
			b.start(b.item("voix.onnx", urls...))
			u := b.wait()
			if u.State != "done" || u.Done != int64(len(payload)) || u.Total != u.Done || !b.complete("voix.onnx") {
				t.Errorf("ended with %+v", u)
			}
			if got := strings.Join(s.log(), ", "); got != c.want {
				t.Errorf("requests: %s, want %s", got, c.want)
			}
		})
	}
}

func TestFailures(t *testing.T) {
	s := serve(t, map[string]http.HandlerFunc{
		"/damaged": func(w http.ResponseWriter, r *http.Request) { w.Write(make([]byte, len(payload))) },
		"/busy": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Retry-After", "3600")
			w.WriteHeader(http.StatusTooManyRequests)
		},
		"/down": func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) },
	})
	plain := "http" + strings.TrimPrefix(s.URL, "https") + "/plain"
	for _, c := range []struct {
		urls []string
		want string
	}{
		{[]string{s.URL + "/none"}, "isn't available right now"},
		{[]string{s.URL + "/none", s.URL + "/nor-here"}, "isn't available right now"},
		{[]string{plain, s.URL + "/none"}, "Check your internet connection"},
		{[]string{s.URL + "/damaged"}, "arrived damaged"},
		{[]string{s.URL + "/busy"}, "busy"},
		{[]string{s.URL + "/down"}, "Check your internet connection"},
		{[]string{plain}, "Check your internet connection"},
	} {
		b := newBench(t, s)
		b.start(b.item("x", c.urls...))
		if u := b.wait(); u.State != "failed" || !strings.Contains(u.Error, c.want) {
			t.Errorf("%s: %+v", c.urls, u)
		}
		if _, err := os.Stat(b.path("x")); err == nil {
			t.Error("a bad file was kept as finished")
		}
	}
}

func TestDiskProblems(t *testing.T) {
	s := serve(t, map[string]http.HandlerFunc{"/a": good})
	b := newBench(t, s)
	b.free = spare + uint64(len(payload)) - 1
	b.start(b.item("x", s.URL+"/a"))
	if u := b.wait(); u.State != "failed" || !strings.Contains(u.Error, "only 105 MB is free") {
		t.Errorf("%+v", u)
	}
	if len(s.log()) != 0 {
		t.Error("asked the server although the file does not fit")
	}
	b.part("x", payload[:1]) // one byte less to fetch: now it fits
	b.start(b.item("x", s.URL+"/a"))
	if u := b.wait(); u.State != "done" {
		t.Errorf("%+v", u)
	}

	os.WriteFile(filepath.Join(b.dir, "file"), nil, 0o600)
	blocked := b.item("x", s.URL+"/a")
	blocked.Path = filepath.Join(b.dir, "file", "x")
	b.start(blocked)
	if u := b.wait(); u.State != "failed" || strings.Contains(u.Error, "internet") {
		t.Errorf("a local problem was blamed on the network: %+v", u)
	}
}

func TestCancelKeepsPartAndResumes(t *testing.T) {
	var slow atomic.Bool
	slow.Store(true)
	s := serve(t, map[string]http.HandlerFunc{"/a": func(w http.ResponseWriter, r *http.Request) {
		if slow.Load() {
			w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
			w.Write(payload[:100_000])
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			return
		}
		good(w, r)
	}})
	b := newBench(t, s)
	b.stall = time.Minute
	b.start(b.item("x", s.URL+"/a"))
	b.start(b.item("y", s.URL+"/a")) // waits its turn
	for {
		if n, _ := partSize(b.path("x")); n == 100_000 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !b.Busy("m") || !b.Busy("") || b.Busy("other") {
		t.Error("wrong busy state")
	}
	begin := time.Now()
	b.Cancel("m")
	if d := time.Since(begin); d > time.Second {
		t.Error("cancel took", d)
	}
	if u, v := b.wait(), b.wait(); u.State != "cancelled" || v.State != "cancelled" || b.Busy("") {
		t.Errorf("%+v %+v", u, v)
	}
	slow.Store(false)
	b.start(b.item("x", s.URL+"/a"))
	if u := b.wait(); u.State != "done" || !b.complete("x") {
		t.Errorf("%+v", u)
	}
	if log := s.log(); log[len(log)-1] != "/a bytes=100000-" {
		t.Error("did not resume:", log)
	}
}

func TestTwoFilesAtOnceAndSteadyProgress(t *testing.T) {
	var now, most atomic.Int32
	s := serve(t, map[string]http.HandlerFunc{"/a": func(w http.ResponseWriter, r *http.Request) {
		most.Store(max(most.Load(), now.Add(1)))
		defer now.Add(-1)
		for i := range 10 {
			w.Write(payload[i*30_000 : (i+1)*30_000])
			w.(http.Flusher).Flush()
			time.Sleep(20 * time.Millisecond)
		}
	}})
	b := newBench(t, s)
	begin := time.Now()
	b.start(b.item("1", s.URL+"/a"), b.item("2", s.URL+"/a"), b.item("3", s.URL+"/a"), b.item("4", s.URL+"/a"))
	if u := b.wait(); u.State != "done" || u.Done != 4*int64(len(payload)) {
		t.Errorf("%+v", u)
	}
	if most.Load() != 2 {
		t.Errorf("%d files at once", most.Load())
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if limit := int(time.Since(begin)/reportEvery) + 3; len(b.updates) > limit {
		t.Errorf("%d updates, at most %d expected", len(b.updates), limit)
	}
}

// TestWaitingIsTold has a server that is busy for a while.
func TestWaitingIsTold(t *testing.T) {
	var down atomic.Bool
	down.Store(true)
	s := serve(t, map[string]http.HandlerFunc{"/a": func(w http.ResponseWriter, r *http.Request) {
		if down.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		good(w, r)
	}})
	b := newBench(t, s)
	b.quiet = 300 * time.Millisecond
	b.backoff = func(int) time.Duration { return 100 * time.Millisecond }
	b.start(b.item("a", s.URL+"/a"))
	time.Sleep(2*b.quiet + reportEvery)
	down.Store(false)
	if u := b.wait(); u.State != "done" {
		t.Errorf("%+v", u)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	var states []string
	for _, u := range b.updates {
		states = append(states, u.State)
	}
	if states = slices.Compact(states); !slices.Equal(states, []string{"running", "waiting", "done"}) && !slices.Equal(states, []string{"running", "waiting", "running", "done"}) {
		t.Error(states)
	}
}

func TestQueue(t *testing.T) {
	s := serve(t, map[string]http.HandlerFunc{"/a": good})
	b := newBench(t, s)
	var asked, saved atomic.Int32
	job := func(voice string) Job {
		return Job{Model: "m", Choice: core.Choice{Voice: voice},
			Items: func(context.Context) ([]Item, error) {
				asked.Add(1)
				if saved.Load() > 0 {
					return nil, nil // the first job fetched everything
				}
				time.Sleep(50 * time.Millisecond)
				return []Item{b.item("x", s.URL+"/a")}, nil
			},
			Saved: func(Item) error { saved.Add(1); return nil }}
	}
	for _, v := range []string{"one", "two", "one", "two"} {
		if err := b.Start(job(v)); err != nil {
			t.Fatal(err)
		}
	}
	if u := b.wait(); u.State != "done" || u.Choice.Voice != "one" {
		t.Errorf("%+v", u)
	}
	if u := b.wait(); u.State != "done" || u.Choice.Voice != "two" {
		t.Errorf("%+v", u)
	}
	if asked.Load() != 2 || saved.Load() != 1 {
		t.Errorf("asked %d times, saved %d", asked.Load(), saved.Load())
	}
	b.Close()
	if err := b.Start(job("late")); err == nil {
		t.Error("started after Close")
	}
}

func TestTryAgainRightAfterFailure(t *testing.T) {
	s := serve(t, nil)
	b := newBench(t, s)
	for range 50 {
		b.start(b.item("x", s.URL+"/none"))
		if u := b.wait(); u.State != "failed" {
			t.Fatalf("%+v", u)
		}
	}
}

func TestSavedErrorFailsTheJob(t *testing.T) {
	s := serve(t, map[string]http.HandlerFunc{"/a": good})
	b := newBench(t, s)
	b.Start(Job{Model: "m",
		Items: func(context.Context) ([]Item, error) { return []Item{b.item("x", s.URL+"/a")}, nil },
		Saved: func(Item) error { return errors.New("no") }})
	if u := b.wait(); u.State != "failed" {
		t.Errorf("%+v", u)
	}
}

func TestURLs(t *testing.T) {
	spec := &core.ModelSpec{Sources: map[string]core.Source{"hf": {Repo: "a/b", Revision: "abc"}}}
	f := core.File{Path: "x.onnx", Source: "hf", Remote: "pt/tugão #1/x.onnx", Mirror: "a-x.onnx", URLs: []string{"https://example.org/x"}}
	hub := "https://huggingface.co/a/b/resolve/abc/pt/tug%C3%A3o%20%231/x.onnx"
	want := []string{hub, mirrorBase + "a-x.onnx", "https://example.org/x"}
	if got := URLs(spec, f); !slices.Equal(got, want) {
		t.Error(got)
	}
	spec.PreferMirror = true
	want[0], want[1] = want[1], want[0]
	if got := URLs(spec, f); !slices.Equal(got, want) {
		t.Error(got)
	}
	f.Mirror, f.Remote = "", ""
	if got := URLs(spec, f); got[0] != "https://huggingface.co/a/b/resolve/abc/x.onnx" || len(got) != 2 {
		t.Error(got)
	}
}

func TestRetryAfter(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for v, want := range map[string]time.Duration{
		"": 0, "7": 7 * time.Second, " 7 ": 7 * time.Second, "-5": 0, "soon": 0,
		"Thu, 01 Jan 2026 00:01:00 GMT": time.Minute, "Wed, 31 Dec 2025 00:00:00 GMT": 0,
	} {
		if got := retryAfter(v, now); got != want {
			t.Errorf("%q: %v", v, got)
		}
	}
}

func TestBackoffGrowsAndStops(t *testing.T) {
	for fails, most := range map[int]time.Duration{1: time.Second, 3: 4 * time.Second, 40: maxBackoff} {
		if d := backoff(fails); d < most/2 || d > most {
			t.Errorf("%d: %v", fails, d)
		}
	}
}

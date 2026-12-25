package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/download"
)

// fakeGitHub holds one release. It answers questions like the real one, and
// takes the place of the gh command.
type fakeGitHub struct {
	exists  bool
	body    string
	files   []releaseFile
	calls   []string
	uploads []error // results of the next uploads; nil = works
	kept    bool    // an upload that fails leaves its file there all the same
}

func (g *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	const base = "/repos/" + repository + "/releases/"
	switch {
	case !g.exists:
		http.NotFound(w, r)
	case r.URL.Path == base+"tags/"+releaseTag:
		json.NewEncoder(w).Encode(map[string]any{"id": 7, "body": strings.ReplaceAll(g.body, "\n", "\r\n")})
	case r.URL.Path == base+"7/assets":
		size, _ := strconv.Atoi(r.FormValue("per_page"))
		page, _ := strconv.Atoi(r.FormValue("page"))
		from := min((page-1)*size, len(g.files))
		json.NewEncoder(w).Encode(g.files[from:min(from+size, len(g.files))])
	default:
		http.Error(w, "unexpected "+r.URL.String(), http.StatusBadRequest)
	}
}

func (g *fakeGitHub) gh(_ context.Context, args ...string) error {
	g.calls = append(g.calls, args[1])
	switch args[1] {
	case "create":
		if !slices.Contains(args, "--prerelease") || !slices.Contains(args, "--latest=false") {
			return errors.New("the release would be offered as the newest version")
		}
		g.exists, g.body = true, args[slices.Index(args, "--notes")+1]
	case "edit":
		g.body = args[slices.Index(args, "--notes")+1]
	case "upload":
		b, err := os.ReadFile(args[3])
		if err != nil {
			return err
		}
		if len(g.uploads) > 0 {
			err, g.uploads = g.uploads[0], g.uploads[1:]
		}
		if err == nil || g.kept {
			g.files = append(g.files, releaseFile{Name: filepath.Base(args[3]), Size: int64(len(b)), State: "uploaded", Digest: "sha256:" + digest(string(b))})
		}
		return err
	default:
		return fmt.Errorf("unexpected gh %v", args)
	}
	return nil
}

func (g *fakeGitHub) names() string {
	var names []string
	for _, f := range g.files {
		names = append(names, f.Name)
	}
	return strings.Join(names, " ")
}

// originalsOf gives every file its content without a network.
func originalsOf(ctx context.Context, items []download.Item) error {
	for _, it := range items {
		content := map[string]string{digest("model"): "model", digest("voice"): "voice"}[it.SHA256]
		if content == "" {
			return errors.New("the source is gone")
		}
		if err := errors.Join(os.MkdirAll(filepath.Dir(it.Path), 0o755), os.WriteFile(it.Path, []byte(content), 0o644)); err != nil {
			return err
		}
	}
	return ctx.Err()
}

func shrinkTiny(_ context.Context, _, in, out string) error {
	b, err := os.ReadFile(filepath.Join(in, "onnx", "model.onnx"))
	if err != nil || string(b) != "model" {
		return fmt.Errorf("the input is %q, %w", b, err)
	}
	return os.WriteFile(filepath.Join(out, "small.onnx"), []byte("small"), 0o644)
}

func newMirror(t *testing.T, g *fakeGitHub) *mirror {
	t.Helper()
	t.Setenv("TMPDIR", t.TempDir())
	srv := httptest.NewServer(g)
	t.Cleanup(srv.Close)
	return &mirror{
		inventory: read(t, project(t, tiny(), tinyNotice)), out: io.Discard,
		github: &github{api: srv.URL, gh: g.gh}, fetch: originalsOf, convert: shrinkTiny,
		waits: []time.Duration{time.Millisecond, time.Millisecond},
	}
}

func bring(t *testing.T, m *mirror) error {
	t.Helper()
	p, err := m.plan(t.Context())
	if err != nil {
		return err
	}
	err = m.apply(t.Context(), p)
	if left, _ := filepath.Glob(filepath.Join(os.TempDir(), "teeter-totter-models-*")); len(left) > 0 {
		t.Error("left behind:", left)
	}
	return err
}

func TestUpload(t *testing.T) {
	g := &fakeGitHub{}
	m := newMirror(t, g)
	var out bytes.Buffer
	m.out = &out
	p, err := m.plan(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	m.print(p)
	for _, want := range []string{"does not exist yet", "copy     5 bytes  tiny-model.onnx\n", "make     5 bytes  tiny-small.onnx with tiny.py\n", "Files in the release: 0 of 4\n", "To copy: 2 (10 bytes)\n"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("the plan does not say %q:\n%s", want, &out)
		}
	}
	if len(g.calls) > 0 {
		t.Fatal("a plan changes nothing", g.calls)
	}
	if err := bring(t, m); err != nil {
		t.Fatal(err)
	}
	if want := m.notices["tiny"] + " tiny-model.onnx tiny-ann.bin tiny-small.onnx"; g.names() != want {
		t.Errorf("uploaded %s, want %s", g.names(), want)
	}
	if g.body != m.description() {
		t.Error("unexpected description:", g.body)
	}

	g.calls = nil
	if err := bring(t, m); err != nil || len(g.calls) > 0 {
		t.Error("nothing was left to do:", g.calls, err)
	}

	g.body, g.files = "old", slices.Delete(g.files, 3, 4)
	if err := bring(t, m); err != nil || strings.Join(g.calls, " ") != "upload edit" || g.body != m.description() {
		t.Error(g.calls, err)
	}
}

func TestManyFiles(t *testing.T) {
	g := &fakeGitHub{exists: true}
	for i := range 250 {
		g.files = append(g.files, releaseFile{Name: strconv.Itoa(i)})
	}
	if r, err := newMirror(t, g).github.release(t.Context()); err != nil || len(r.files) != 250 {
		t.Error(r, err)
	}
}

func TestNothingIsReplaced(t *testing.T) {
	for name, tt := range map[string]struct {
		there releaseFile
		want  string
	}{
		"other content": {releaseFile{Size: 5, State: "uploaded", Digest: "sha256:" + digest("other")}, "give the new file a new name"},
		"other size":    {releaseFile{Size: 6, State: "uploaded"}, "give the new file a new name"},
		"broken off":    {releaseFile{State: "starter"}, "gh release delete-asset models-v1 tiny-ann.bin"},
		"no checksum":   {releaseFile{Size: 5, State: "uploaded"}, "does not tell its checksum"},
	} {
		t.Run(name, func(t *testing.T) {
			tt.there.Name = "tiny-ann.bin"
			g := &fakeGitHub{exists: true, files: []releaseFile{tt.there}}
			if err := bring(t, newMirror(t, g)); err == nil || !strings.Contains(err.Error(), tt.want) || len(g.calls) > 0 {
				t.Errorf("got %v after %v, want %q", err, g.calls, tt.want)
			}
		})
	}
}

func TestFailures(t *testing.T) {
	busy := passing{error: errors.New("HTTP 403: secondary rate limit")}
	for name, tt := range map[string]struct {
		change  func(*mirror, *fakeGitHub)
		want    string // "" = works in the end
		uploads int    // tried
	}{
		"busy":           {func(_ *mirror, g *fakeGitHub) { g.uploads = []error{busy, busy} }, "", 6},
		"busy for long":  {func(_ *mirror, g *fakeGitHub) { g.uploads = []error{busy, busy, busy} }, "secondary rate limit", 3},
		"answer lost":    {func(_ *mirror, g *fakeGitHub) { g.uploads, g.kept = []error{busy}, true }, "", 4},
		"not allowed":    {func(_ *mirror, g *fakeGitHub) { g.uploads = []error{errors.New("HTTP 401")} }, "HTTP 401", 1},
		"source is gone": {func(m *mirror, _ *fakeGitHub) { m.assets[1].sha256 = "x" }, "tiny-model.onnx: the source is gone", 3},
		"other result": {func(m *mirror, _ *fakeGitHub) {
			m.convert = func(_ context.Context, _, _, out string) error {
				return os.WriteFile(filepath.Join(out, "small.onnx"), []byte("smaLL"), 0o644)
			}
		}, "but the catalog says 5 and " + digest("small"), 3},
		"no result": {func(m *mirror, _ *fakeGitHub) {
			m.convert = func(context.Context, string, string, string) error { return nil }
		}, "tiny.py: ", 3},
		"conversion failed": {func(m *mirror, _ *fakeGitHub) { m.convert = converter{python: "tt-no-python"}.run }, "tt-no-python tiny.py", 3},
	} {
		t.Run(name, func(t *testing.T) {
			g := &fakeGitHub{exists: true}
			m := newMirror(t, g)
			tt.change(m, g)
			err := bring(t, m)
			if (err == nil) != (tt.want == "") || err != nil && !strings.Contains(err.Error(), tt.want) {
				t.Errorf("got %v, want %q", err, tt.want)
			}
			uploads := 0
			for _, c := range g.calls {
				if c == "upload" {
					uploads++
				}
			}
			if uploads != tt.uploads {
				t.Errorf("%d uploads were tried, want %d", uploads, tt.uploads)
			}
		})
	}
}

func TestCancel(t *testing.T) {
	g := &fakeGitHub{exists: true}
	m := newMirror(t, g)
	ctx, cancel := context.WithCancel(t.Context())
	m.fetch = func(ctx context.Context, _ []download.Item) error { cancel(); return ctx.Err() }
	p, err := m.plan(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := m.apply(ctx, p); !errors.Is(err, context.Canceled) || g.names() != m.notices["tiny"] {
		t.Error(err, g.names())
	}
}

func TestGitHubIsBusy(t *testing.T) {
	var asked int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if asked++; asked == 1 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Header.Get("Authorization") != "Bearer key" {
			t.Error("the key was not sent")
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	g := &github{api: srv.URL, token: "key", waits: []time.Duration{0}}
	start := time.Now()
	if r, err := g.release(t.Context()); r != nil || err != nil || time.Since(start) < time.Second {
		t.Error(r, err, time.Since(start))
	}
	g.waits, asked = nil, 0
	if _, err := g.release(t.Context()); err == nil {
		t.Error("no error")
	}
}

// useServer sends every https request of the program to a test server.
func useServer(t *testing.T, h http.HandlerFunc) {
	t.Helper()
	srv := httptest.NewTLSServer(h)
	old := http.DefaultTransport
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.Proxy = nil
	tr.TLSClientConfig.InsecureSkipVerify = true // it answers for names it has no certificate for
	dial := tr.DialContext
	tr.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return dial(ctx, network, srv.Listener.Addr().String())
	}
	http.DefaultTransport = tr
	t.Cleanup(func() { http.DefaultTransport = old; srv.Close() })
}

func TestFetch(t *testing.T) {
	useServer(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/good":
			io.WriteString(w, "model")
		case "/slow":
			w.(http.Flusher).Flush()
			<-r.Context().Done()
		default:
			http.NotFound(w, r)
		}
	})
	dir := t.TempDir()
	item := download.Item{Path: filepath.Join(dir, "in", "a.onnx"), Bytes: 5, SHA256: digest("model"), URLs: []string{"https://example.com/bad", "https://example.com/good"}}
	if err := fetch(t.Context(), []download.Item{item}); err != nil {
		t.Fatal(err)
	}
	if err := verify(item.Path, asset{name: "a", bytes: 5, sha256: digest("model")}); err != nil {
		t.Error(err)
	}
	item.Path, item.URLs = filepath.Join(dir, "b.onnx"), item.URLs[:1]
	if err := fetch(t.Context(), []download.Item{item}); err == nil {
		t.Error("no error for a missing file")
	}
	item.URLs = []string{"https://example.com/slow"}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := fetch(ctx, []download.Item{item}); !errors.Is(err, context.DeadlineExceeded) || time.Since(start) > time.Second {
		t.Error(err, time.Since(start))
	}
}

func TestCheckPublic(t *testing.T) {
	const base = "/" + repository + "/releases/download/" + releaseTag + "/"
	useServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead || r.Header.Get("Authorization") != "" {
			t.Error("unexpected request", r.Method, r.Header)
		}
		switch r.URL.Path {
		case base + "good":
			http.Redirect(w, r, "https://files.example.com/good", http.StatusFound)
		case base + "unsafe":
			http.Redirect(w, r, "http://files.example.com/good", http.StatusFound)
		case "/good":
			w.Header().Set("Content-Length", "5")
		default:
			http.NotFound(w, r)
		}
	})
	var out bytes.Buffer
	err := checkPublic(t.Context(), &out, []asset{{name: "good", bytes: 5}, {name: "good", bytes: 6}, {name: "missing"}, {name: "unsafe", bytes: 5}}, nil)
	if out.String() != "1 of 4 files can be downloaded\n" {
		t.Error(out.String())
	}
	for _, want := range []string{"good: the server has 5 bytes, but the catalog says 6", "missing: github.com answered 404", "does not follow a redirection to files.example.com"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("got %v, want %q", err, want)
		}
	}
}

func TestRunGH(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "gh"), []byte("#!/bin/sh\necho \"HTTP $3: no\" >&2\nexit $2\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := runGH(t.Context(), "release", "0", "200"); err != nil {
		t.Skip("this system does not run shell scripts:", err)
	}
	var p passing
	if err := runGH(t.Context(), "release", "1", "502"); !errors.As(err, &p) || !strings.Contains(err.Error(), "HTTP 502: no") {
		t.Error(err)
	}
	if err := runGH(t.Context(), "release", "1", "422"); err == nil || errors.As(err, &p) {
		t.Error(err)
	}
}

// TestConversions makes every file of our own from the real models, and compares
// it with the catalog. TT_PYTHON is a Python with the packages of
// tools/convert/requirements.txt.
func TestConversions(t *testing.T) {
	models, python := os.Getenv("TT_MODELS"), os.Getenv("TT_PYTHON")
	if models == "" || python == "" {
		t.Skip("TT_MODELS or TT_PYTHON is not set")
	}
	inv := read(t, "../..")
	run := converter{folder: "../convert", python: python}.run
	for _, c := range inv.conversions {
		t.Run(c.Script, func(t *testing.T) {
			in, out := filepath.Join(models, c.Repo), t.TempDir()
			for _, i := range c.Inputs {
				if _, err := os.Stat(filepath.Join(in, i.path)); err != nil {
					t.Skip(err)
				}
			}
			if err := run(t.Context(), c.Script, in, out); err != nil {
				t.Fatal(err)
			}
			for file, name := range c.Outputs {
				i := slices.IndexFunc(inv.assets, func(a asset) bool { return a.name == name })
				if err := verify(filepath.Join(out, file), inv.assets[i]); err != nil {
					t.Error(err)
				}
			}
		})
	}
}

func TestDescription(t *testing.T) {
	inv := read(t, project(t, tiny(), tinyNotice))
	want := "| [Tiny](https://example.org/tiny) | MIT | 3 | " + core.Size(15) + " | [" + inv.notices["tiny"] + "]("
	if text := inv.description(); !strings.Contains(text, want) {
		t.Errorf("got %s, want %s", text, want)
	}
}

func TestConversionDoesNotSeeTheKey(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip(err)
	}
	t.Setenv("GH_TOKEN", "secret")
	t.Setenv("GITHUB_TOKEN", "secret")
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "a.py"), []byte(`test "$1$2$GH_TOKEN$GITHUB_TOKEN" = inout`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := (converter{folder: dir, python: "sh"}).run(t.Context(), "a.py", "in", "out"); err != nil {
		t.Error(err)
	}
}

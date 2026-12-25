package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/download"
)

// mirror brings the release in line with the inventory.
type mirror struct {
	*inventory
	github  *github
	out     io.Writer
	fetch   func(context.Context, []download.Item) error
	convert func(ctx context.Context, script, in, out string) error
	waits   []time.Duration // between tries of one upload
}

type plan struct {
	release *release // nil when it has to be created
	missing []asset
}

// plan compares the release with the inventory.
func (m *mirror) plan(ctx context.Context) (*plan, error) {
	r, err := m.github.release(ctx)
	if err != nil {
		return nil, err
	}
	p := &plan{release: r}
	var problems []error
	for _, a := range m.assets {
		have, ok := releaseFile{}, false
		if r != nil {
			have, ok = r.files[a.name]
		}
		if !ok {
			p.missing = append(p.missing, a)
		} else if err := same(a, have); err != nil {
			problems = append(problems, err)
		}
	}
	return p, errors.Join(problems...)
}

// maker names the conversion that makes a file, if one does.
func (inv *inventory) maker(a asset) *conversion {
	for i, c := range inv.conversions {
		for _, name := range c.Outputs {
			if name == a.name {
				return &inv.conversions[i]
			}
		}
	}
	return nil
}

func (m *mirror) print(p *plan) {
	if p.release == nil {
		fmt.Fprintf(m.out, "The release %s of %s does not exist yet.\n", releaseTag, repository)
	}
	total := map[string]int64{}
	count := map[string]int{}
	for _, a := range p.missing {
		verb, origin := "copy", ""
		if a.text != nil {
			verb = "write"
		} else if c := m.maker(a); c != nil {
			verb, origin = "make", " with "+c.Script
		}
		total[verb] += a.bytes
		count[verb]++
		fmt.Fprintf(m.out, "%-5s  %9s  %s%s\n", verb, core.Size(a.bytes), a.name, origin)
	}
	fmt.Fprintf(m.out, "\nFiles in the release: %d of %d\n", len(m.assets)-len(p.missing), len(m.assets))
	for _, verb := range []string{"write", "copy", "make"} {
		if count[verb] > 0 {
			fmt.Fprintf(m.out, "To %s: %d (%s)\n", verb, count[verb], core.Size(total[verb]))
		}
	}
}

// apply uploads what is missing, one file at a time to need little disk space.
// A file that cannot be fetched does not hold up the others. An upload that
// fails ends the work, because the next one would fail as well.
func (m *mirror) apply(ctx context.Context, p *plan) error {
	if p.release == nil {
		if err := m.github.create(ctx, m.description()); err != nil {
			return err
		}
	}
	var failed []error
	for _, step := range m.steps(p) {
		err := inTemp(func(dir string) error { return step(ctx, dir) })
		if err != nil {
			failed = append(failed, err)
		}
		if u := (uploadError{}); errors.As(err, &u) || ctx.Err() != nil {
			break
		}
	}
	if len(failed) > 0 {
		return errors.Join(failed...)
	}
	return m.finish(ctx)
}

// steps returns one function for each missing file or conversion. It is given
// an empty folder.
func (m *mirror) steps(p *plan) []func(ctx context.Context, dir string) error {
	var steps []func(context.Context, string) error
	var planned []*conversion
	for _, a := range p.missing {
		c := m.maker(a)
		switch {
		case a.text != nil:
			steps = append(steps, func(ctx context.Context, dir string) error { return m.write(ctx, a, dir) })
		case c == nil:
			steps = append(steps, func(ctx context.Context, dir string) error { return m.copy(ctx, a, dir) })
		case !slices.Contains(planned, c):
			planned = append(planned, c)
			steps = append(steps, func(ctx context.Context, dir string) error { return m.make(ctx, c, p.missing, dir) })
		}
	}
	return steps
}

func inTemp(f func(dir string) error) error {
	dir, err := os.MkdirTemp("", "teeter-totter-models-")
	if err != nil {
		return err
	}
	return errors.Join(f(dir), os.RemoveAll(dir))
}

func (m *mirror) write(ctx context.Context, a asset, dir string) error {
	path := filepath.Join(dir, a.name)
	if err := os.WriteFile(path, a.text, 0o644); err != nil {
		return err
	}
	return m.put(ctx, a, path)
}

func (m *mirror) copy(ctx context.Context, a asset, dir string) error {
	fmt.Fprintf(m.out, "copying %s, %s\n", a.name, core.Size(a.bytes))
	path := filepath.Join(dir, a.name)
	if err := m.fetch(ctx, []download.Item{{Path: path, Bytes: a.bytes, SHA256: a.sha256, URLs: a.urls}}); err != nil {
		return fmt.Errorf("%s: %w", a.name, err)
	}
	return m.put(ctx, a, path)
}

// make runs a conversion and uploads those of its files that are missing.
func (m *mirror) make(ctx context.Context, c *conversion, missing []asset, dir string) error {
	fmt.Fprintf(m.out, "running %s\n", c.Script)
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	if err := errors.Join(os.Mkdir(in, 0o755), os.Mkdir(out, 0o755)); err != nil {
		return err
	}
	if err := m.fetch(ctx, c.items(in)); err != nil {
		return fmt.Errorf("%s: %w", c.Script, err)
	}
	if err := m.convert(ctx, c.Script, in, out); err != nil {
		return err
	}
	for file, name := range c.Outputs {
		i := slices.IndexFunc(missing, func(a asset) bool { return a.name == name })
		if i < 0 {
			continue
		}
		path := filepath.Join(dir, name)
		if err := os.Rename(filepath.Join(out, filepath.FromSlash(file)), path); err != nil {
			return fmt.Errorf("%s: %w", c.Script, err)
		}
		if err := verify(path, missing[i]); err != nil {
			return fmt.Errorf("%s: %w", c.Script, err)
		}
		if err := m.put(ctx, missing[i], path); err != nil {
			return err
		}
	}
	return nil
}

func verify(path string, a asset) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return err
	}
	if sum := hex.EncodeToString(h.Sum(nil)); n != a.bytes || sum != a.sha256 {
		return fmt.Errorf("%s has %d bytes and the sha256 %s, but the catalog says %d and %s. Were the packages of requirements.txt used?", a.name, n, sum, a.bytes, a.sha256)
	}
	return nil
}

type uploadError struct{ error }

func (e uploadError) Unwrap() error { return e.error }

// put uploads a file. GitHub limits the number of uploads in a minute and in an
// hour, so failures of that kind are waited out.
func (m *mirror) put(ctx context.Context, a asset, path string) error {
	fmt.Fprintf(m.out, "uploading %s\n", a.name)
	first := true
	err := patiently(ctx, m.waits, func() error {
		if !first {
			if there, err := m.arrived(ctx, a); there || err != nil {
				return err
			}
		}
		first = false
		return m.github.upload(ctx, path)
	})
	if err != nil {
		return uploadError{err}
	}
	return nil
}

// arrived reports whether a file is in the release: an upload may succeed
// although its answer gets lost.
func (m *mirror) arrived(ctx context.Context, a asset) (bool, error) {
	r, err := m.github.release(ctx)
	if err != nil {
		return false, err
	}
	if r == nil {
		return false, fmt.Errorf("the release %s is gone", releaseTag)
	}
	have, ok := r.files[a.name]
	if !ok {
		return false, nil
	}
	return true, same(a, have)
}

// finish checks what GitHub has received, and brings the description up to date.
func (m *mirror) finish(ctx context.Context) error {
	return patiently(ctx, m.waits, func() error {
		p, err := m.plan(ctx)
		if err != nil {
			return err
		}
		if len(p.missing) > 0 || p.release == nil {
			return passing{error: fmt.Errorf("%d files are not in the release yet", len(p.missing))}
		}
		if tidy(p.release.Body) == tidy(m.description()) {
			return nil
		}
		return m.github.describe(ctx, m.description())
	})
}

func tidy(s string) string { return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n")) }

// checkPublic asks for the headers of every file without a key, at the address
// that the app uses.
func checkPublic(ctx context.Context, out io.Writer, assets []asset, waits []time.Duration) error {
	client := &http.Client{Timeout: time.Minute, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if r.URL.Scheme != "https" || len(via) >= 10 {
			return fmt.Errorf("the app does not follow a redirection to %s", r.URL.Host)
		}
		return nil
	}}
	var failed []error
	for _, a := range assets {
		if err := patiently(ctx, waits, func() error { return checkHeaders(ctx, client, a) }); err != nil {
			failed = append(failed, err)
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
	}
	fmt.Fprintf(out, "%d of %d files can be downloaded\n", len(assets)-len(failed), len(assets))
	return errors.Join(failed...)
}

func checkHeaders(ctx context.Context, client *http.Client, a asset) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, publicURL(a.name), nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return passing{error: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return refused(a.name, resp)
	}
	if resp.ContentLength != a.bytes {
		return fmt.Errorf("%s: the server has %d bytes, but the catalog says %d", a.name, resp.ContentLength, a.bytes)
	}
	return nil
}

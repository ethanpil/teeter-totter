package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/download"
)

const (
	repository = "ethanpil/teeter-totter"
	releaseTag = "models-v1"
)

// publicURL is where the app looks for a file.
func publicURL(name string) string {
	return download.URLs(&core.ModelSpec{}, core.File{Mirror: name})[0]
}

type release struct {
	ID    int64  `json:"id"`
	Body  string `json:"body"`
	files map[string]releaseFile
}

type releaseFile struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	State  string `json:"state"`
	Digest string `json:"digest"`
}

// github reads through the web interface, which needs no key for a public
// repository, and changes things with the gh command.
type github struct {
	api   string
	token string // may be empty
	gh    func(ctx context.Context, args ...string) error
	waits []time.Duration // between tries of one question
}

func newGitHub() *github {
	return &github{
		api:   cmp.Or(os.Getenv("GITHUB_API_URL"), "https://api.github.com"),
		token: cmp.Or(os.Getenv("GH_TOKEN"), os.Getenv("GITHUB_TOKEN")),
		gh:    runGH,
		waits: []time.Duration{5 * time.Second, 30 * time.Second},
	}
}

// passing is a failure that may be over after a while.
type passing struct {
	error
	wait time.Duration // asked for by the server
}

func (e passing) Unwrap() error { return e.error }

// patiently repeats f after each of the waits, as long as its failures are
// passing ones.
func patiently(ctx context.Context, waits []time.Duration, f func() error) error {
	for _, wait := range waits {
		err := f()
		var p passing
		if err == nil || !errors.As(err, &p) || ctx.Err() != nil {
			return err
		}
		wait = max(wait, min(p.wait, time.Hour))
		fmt.Fprintf(os.Stderr, "%v; trying again in %s\n", err, wait)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(wait):
		}
	}
	return f()
}

// passingWords are what gh says when it may be worth trying again.
var passingWords = regexp.MustCompile(`(?i)HTTP (429|5\d\d)|rate limit|timed? ?out|connection (reset|refused)|error connecting|unexpected EOF`)

func runGH(ctx context.Context, args ...string) error {
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.WaitDelay = 5 * time.Second
	said, err := cmd.CombinedOutput()
	if err == nil {
		return nil
	}
	err = fmt.Errorf("gh %s: %w: %s", strings.Join(args[:min(2, len(args))], " "), err, bytes.TrimSpace(said))
	if passingWords.Match(said) {
		return passing{error: err}
	}
	return err
}

func (g *github) get(ctx context.Context, path string, v any) error {
	return patiently(ctx, g.waits, func() error { return g.ask(ctx, path, v) })
}

func (g *github) ask(ctx context.Context, path string, v any) error {
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, g.api+"/repos/"+repository+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "teeter-totter")
	if g.token != "" {
		req.Header.Set("Authorization", "Bearer "+g.token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return passing{error: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return refused("the release", resp)
	}
	if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
		return passing{error: fmt.Errorf("%s: %w", req.URL, err)}
	}
	return nil
}

var errNotFound = errors.New("not found")

// refused describes an answer without a result.
func refused(what string, resp *http.Response) error {
	err := fmt.Errorf("%s: %s answered %s", what, resp.Request.URL.Host, resp.Status)
	wait, _ := strconv.Atoi(resp.Header.Get("Retry-After")) // absent or a date: our own waits do
	limited := resp.StatusCode == http.StatusForbidden && (wait > 0 || resp.Header.Get("X-Ratelimit-Remaining") == "0")
	switch {
	case limited, resp.StatusCode == http.StatusTooManyRequests, resp.StatusCode >= 500:
		return passing{err, time.Duration(wait) * time.Second}
	case resp.StatusCode == http.StatusNotFound:
		return fmt.Errorf("%w: %w", errNotFound, err)
	}
	return err
}

// release returns nil when there is none yet.
func (g *github) release(ctx context.Context) (*release, error) {
	r := &release{files: map[string]releaseFile{}}
	err := g.get(ctx, "/releases/tags/"+releaseTag, r)
	if errors.Is(err, errNotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	const most = 100 // files in one answer
	for page := 1; ; page++ {
		var files []releaseFile
		if err := g.get(ctx, fmt.Sprintf("/releases/%d/assets?per_page=%d&page=%d", r.ID, most, page), &files); err != nil {
			return nil, err
		}
		for _, f := range files {
			r.files[f.Name] = f
		}
		if len(files) < most {
			return r, nil
		}
	}
}

// same explains why a file in the release is not the one we want.
func same(a asset, have releaseFile) error {
	switch {
	case have.State != "uploaded":
		return fmt.Errorf("%s: an earlier upload was broken off and its remains are in the way. Remove them with: gh release delete-asset %s %s --repo %s", a.name, releaseTag, a.name, repository)
	case have.Size != a.bytes || have.Digest != "" && have.Digest != "sha256:"+a.sha256:
		return fmt.Errorf("%s: the release has another file of that name (%d bytes, %s). Released versions of the app rely on it, so give the new file a new name in the catalog", a.name, have.Size, have.Digest)
	case have.Digest == "":
		return passing{error: fmt.Errorf("%s: GitHub does not tell its checksum", a.name)}
	}
	return nil
}

func (g *github) create(ctx context.Context, notes string) error {
	return g.gh(ctx, "release", "create", releaseTag, "--repo", repository, "--title", "Model files", "--notes", notes, "--prerelease", "--latest=false")
}

func (g *github) describe(ctx context.Context, notes string) error {
	return g.gh(ctx, "release", "edit", releaseTag, "--repo", repository, "--notes", notes)
}

func (g *github) upload(ctx context.Context, path string) error {
	return g.gh(ctx, "release", "upload", releaseTag, path, "--repo", repository)
}

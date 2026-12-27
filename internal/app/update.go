package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/semver"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

const (
	releasesAPI   = "https://api.github.com/repos/ethanpil/teeter-totter/releases?per_page=30"
	releasesPage  = "https://github.com/ethanpil/teeter-totter/releases/"
	updateEvery   = 24 * time.Hour
	updateTimeout = 15 * time.Second
	maxAnswer     = 32 << 20
	maxNotes      = 5000 // characters
)

// Update tells about the newest version.
type Update struct {
	Available bool   `json:"available"` // it is newer than this copy
	Unknown   bool   `json:"unknown"`   // this copy has no version number to compare with
	Version   string `json:"version"`   // "" = none was published
	URL       string `json:"url"`
	Notes     string `json:"notes"`
}

type release struct {
	Tag        string `json:"tag_name"`
	URL        string `json:"html_url"`
	Notes      string `json:"body"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
}

// updateCheck asks GitHub for the list of releases and remembers the answer.
type updateCheck struct {
	file, version, api string

	mu sync.Mutex
}

// lastAnswer is what is kept between starts.
type lastAnswer struct {
	Asked  time.Time `json:"asked"`
	Newest Update    `json:"newest"`
}

func newUpdateCheck(file, version string) *updateCheck {
	return &updateCheck{file: file, version: version, api: releasesAPI}
}

// daily asks once a day at most, and answers from memory in between. A copy
// without a version number has nothing to compare, so it does not ask.
func (u *updateCheck) daily(ctx context.Context) (Update, error) {
	if !u.versioned() {
		return Update{Unknown: true}, nil
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	var last lastAnswer
	if err := store.ReadJSON(u.file, &last); err != nil && !errors.Is(err, fs.ErrNotExist) {
		slog.Warn("last update check forgotten", "error", err)
	}
	// The answer may be from a test version that used the same data folder.
	wrong := isBeta(last.Newest.Version) && !isBeta(u.version)
	if age := time.Since(last.Asked); age < 0 || age >= updateEvery || wrong {
		return u.ask(ctx)
	}
	return u.compare(last.Newest), nil
}

// now always asks.
func (u *updateCheck) now(ctx context.Context) (Update, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.ask(ctx)
}

func (u *updateCheck) ask(ctx context.Context) (Update, error) {
	releases, err := u.fetch(ctx)
	if err != nil {
		return Update{}, err
	}
	found := newest(releases, !u.versioned() || isBeta(u.version))
	if err := store.WriteJSON(u.file, lastAnswer{Asked: time.Now(), Newest: found}); err != nil {
		slog.Warn("update check not remembered", "error", err)
	}
	return u.compare(found), nil
}

func (u *updateCheck) compare(found Update) Update {
	found.Unknown = !u.versioned()
	found.Available = !found.Unknown && semver.Compare("v"+found.Version, "v"+u.version) > 0
	return found
}

// versioned is false for a copy that was built from source.
func (u *updateCheck) versioned() bool { return semver.IsValid("v" + u.version) }

func isBeta(version string) bool { return semver.Prerelease("v"+version) != "" }

// newest picks the highest version. Test versions count only for people who
// already use one. Other releases, such as the one that holds models, have
// names that are not versions.
func newest(all []release, beta bool) Update {
	var best Update
	for _, r := range all {
		if r.Draft || !semver.IsValid(r.Tag) || strings.Count(r.Tag, ".") < 2 || !strings.HasPrefix(r.URL, releasesPage) {
			continue
		}
		if !beta && (r.Prerelease || semver.Prerelease(r.Tag) != "") {
			continue
		}
		if semver.Compare(r.Tag, "v"+best.Version) > 0 {
			best = Update{Version: strings.TrimPrefix(r.Tag, "v"), URL: r.URL, Notes: shortened(r.Notes)}
		}
	}
	return best
}

func shortened(notes string) string {
	if r := []rune(notes); len(r) > maxNotes {
		return string(r[:maxNotes]) + "…"
	}
	return notes
}

func (u *updateCheck) fetch(ctx context.Context) ([]release, error) {
	ctx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.api, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "teeter-totter") // GitHub refuses requests without one
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, core.Userf(err, "Check your internet connection and try again")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, core.Userf(fmt.Errorf("%s: %s", u.api, resp.Status), "GitHub isn't available right now. Try again later.")
	}
	var out []release
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&out); err != nil {
		return nil, core.Userf(err, "GitHub isn't available right now. Try again later.")
	}
	return out, nil
}

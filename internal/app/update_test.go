package app

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

func TestNewest(t *testing.T) {
	of := func(tag string, change ...func(*release)) release {
		r := release{Tag: tag, URL: releasesPage + "tag/" + tag}
		for _, c := range change {
			c(&r)
		}
		return r
	}
	draft := func(r *release) { r.Draft = true }
	pre := func(r *release) { r.Prerelease = true }
	elsewhere := func(r *release) { r.URL = "https://example.org/setup.exe" }
	for _, c := range []struct {
		name string
		all  []release
		beta bool
		want string
	}{
		{"none", nil, true, ""},
		{"highest, not first", []release{of("v0.1.0-beta.2"), of("v0.1.0-beta.10", pre), of("v0.1.0-beta.9")}, true, "0.1.0-beta.10"},
		{"final beats beta", []release{of("v0.2.0-beta.3", pre), of("v0.2.0")}, true, "0.2.0"},
		{"no betas for users of final versions", []release{of("v0.3.0-beta.1"), of("v0.2.5", pre), of("v0.2.1")}, false, "0.2.1"},
		{"not a version", []release{of("models-v1"), of("v2"), of("latest")}, true, ""},
		{"draft", []release{of("v9.0.0", draft)}, true, ""},
		{"link to another place", []release{of("v9.0.0", elsewhere)}, true, ""},
	} {
		if got := newest(c.all, c.beta).Version; got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestCheckUpdate(t *testing.T) {
	asked := 0
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.WriteHeader(status)
		// The release with the model files has a long list of them.
		w.Write([]byte(`[{"tag_name":"models-v1","assets":"` + strings.Repeat("x", 8<<20) + `"},{"tag_name":"v0.1.0-beta.2","html_url":"` + releasesPage + `tag/v0.1.0-beta.2","body":"Better.","prerelease":true}]`))
	}))
	defer server.Close()
	a, _ := newTestApp(t)
	a.updates.api = server.URL
	set := func(on bool) {
		t.Helper()
		if _, err := a.store.UpdateSettings(func(s *core.Settings) { s.CheckUpdates = on }); err != nil {
			t.Fatal(err)
		}
	}

	set(false)
	if u, err := a.System.CheckUpdate(t.Context()); err != nil || u.Available || asked != 0 {
		t.Fatal("asked although it is switched off", u, err, asked)
	}
	set(true)
	status = http.StatusForbidden
	if _, err := a.System.CheckUpdate(t.Context()); err == nil {
		t.Error("the refusal was not reported")
	}
	status = http.StatusOK
	want := Update{Available: true, Version: "0.1.0-beta.2", URL: releasesPage + "tag/v0.1.0-beta.2", Notes: "Better."}
	for range 2 {
		if u, err := a.System.CheckUpdate(t.Context()); err != nil || u != want {
			t.Error(u, err)
		}
	}
	if asked != 2 { // the refusal and the answer
		t.Error("asked", asked, "times")
	}

	updated := newUpdateCheck(a.updates.file, "0.1.0-beta.2")
	if u, err := updated.daily(t.Context()); err != nil || u.Available {
		t.Error("the version that runs is offered", u, err)
	}
	final := newUpdateCheck(a.updates.file, "0.0.9")
	final.api = server.URL
	for range 2 {
		if u, err := final.daily(t.Context()); err != nil || u.Available || asked != 3 {
			t.Error("a test version is offered to somebody who uses none, or asked every time", u, err, asked)
		}
	}
	if err := store.WriteJSON(a.updates.file, lastAnswer{Asked: time.Now().Add(-25 * time.Hour), Newest: want}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.System.CheckUpdate(t.Context()); err != nil || asked != 4 {
		t.Error("not asked again the next day", err, asked)
	}

	own := newUpdateCheck(filepath.Join(t.TempDir(), "u.json"), "dev")
	own.api = server.URL
	if u, err := own.daily(t.Context()); err != nil || u.Available || asked != 4 {
		t.Error("a copy built from source asked", u, err)
	}
	want.Available, want.Unknown = false, true
	if u, err := own.now(t.Context()); err != nil || u != want || asked != 5 {
		t.Error("the button on a copy built from source", u, err, asked)
	}
}

func TestLookForUpdateAlwaysAsks(t *testing.T) {
	asked, answer := 0, "[]"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked++
		w.Write([]byte(answer))
	}))
	defer server.Close()
	a, _ := newTestApp(t)
	a.updates.api = server.URL
	if _, err := a.store.UpdateSettings(func(s *core.Settings) { s.CheckUpdates = false }); err != nil {
		t.Fatal(err)
	}
	if u, err := a.System.LookForUpdate(t.Context()); err != nil || u != (Update{}) || asked != 1 {
		t.Error("nothing published:", u, err, asked)
	}
	answer = `[{"tag_name":"v9.0.0-beta.1","html_url":"` + releasesPage + `tag/v9.0.0-beta.1","prerelease":true}]`
	if u, err := a.System.LookForUpdate(t.Context()); err != nil || !u.Available || asked != 2 {
		t.Error("published a minute later:", u, err, asked)
	}
}

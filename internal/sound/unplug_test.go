//go:build cgo && linux

package sound

import (
	"encoding/hex"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// plugIn adds a device that hears what is played on it. It returns its name in
// PulseAudio and the function that takes it away again.
func plugIn(t *testing.T) (name string, unplug func()) {
	t.Helper()
	if _, err := exec.LookPath("pactl"); err != nil {
		t.Skip("needs pactl")
	}
	pactl := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("pactl", args...).CombinedOutput()
		if err != nil {
			t.Fatalf("pactl %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	name = "tt_unplug"
	module := pactl("load-module", "module-null-sink", "sink_name="+name)
	gone := false
	unplug = func() {
		if !gone {
			gone = true
			pactl("unload-module", module)
		}
	}
	t.Cleanup(unplug)
	return name, unplug
}

// TestUnpluggedMicrophone takes the microphone away during a recording.
func TestUnpluggedMicrophone(t *testing.T) {
	s := openLoopback(t)
	name, unplug := plugIn(t)
	id := hex.EncodeToString([]byte(name + ".monitor"))
	r, err := s.Record(RecordOptions{Microphone: id, SampleRate: 48000, Limit: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	wait := func(what string, limit time.Duration, there func(RecorderState) bool) {
		t.Helper()
		for end := time.Now().Add(limit); !there(r.State()); time.Sleep(20 * time.Millisecond) {
			if time.Now().After(end) {
				t.Fatalf("%s: %+v", what, r.State())
			}
		}
	}
	wait("no recording", 5*time.Second, func(st RecorderState) bool { return st.Length > time.Second })
	unplug()
	wait("not noticed", silentFor+time.Second, func(st RecorderState) bool { return st.Lost })
	began := time.Now()
	if _, err := r.Stop(); err != ErrNoSound { // nothing was played, but it was recorded
		t.Error(err)
	}
	if took := time.Since(began); took > time.Second || len(r.pcm) < 48000 {
		t.Errorf("stopped after %s with %d samples", took, len(r.pcm))
	}
}

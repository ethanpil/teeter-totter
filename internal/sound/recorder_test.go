//go:build cgo

package sound

import (
	"testing"
	"testing/synctest"
	"time"
)

// TestDeafRecorder has a microphone that goes away without a word.
func TestDeafRecorder(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		r := &Recorder{rate: 1000, max: 3000, heard: time.Now()}
		lost := func(what string, want bool) {
			t.Helper()
			if st := r.State(); st.Lost != want {
				t.Errorf("%s: %+v", what, st)
			}
		}
		time.Sleep(wakesIn - time.Second)
		lost("still waking up", false)
		for range 4 {
			r.take(nil, make([]byte, 4*1000), 1000)
			time.Sleep(time.Second)
			lost("silent, or full, but there", false)
		}
		time.Sleep(silentFor)
		lost("unplugged", true)

		r = &Recorder{rate: 1000, max: 3000, heard: time.Now()}
		time.Sleep(wakesIn + time.Second)
		lost("never delivered", true)
		r = &Recorder{rate: 1000, max: 3000, heard: time.Now()}
		r.stopped()
		lost("the system said so", true)
	})
}

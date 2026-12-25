package voices

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

// fakeMicrophone hears a good recording and is full after some time.
type fakeMicrophone struct {
	began  time.Time
	fullIn time.Duration
	lostIn time.Duration
	err    error
	stops  int
}

func (m *fakeMicrophone) State() sound.RecorderState {
	d := time.Since(m.began)
	return sound.RecorderState{Length: min(d, m.fullIn), Level: 1.2, Full: d >= m.fullIn, Lost: d >= m.lostIn}
}

func (m *fakeMicrophone) Stop() (sound.Clip, error) {
	m.stops++
	return goodClip(), m.err
}

type studio struct {
	*Booth
	mic *fakeMicrophone

	mu   sync.Mutex
	news []core.RecordingUpdate
}

func newStudio(t *testing.T) *studio {
	st := &studio{mic: &fakeMicrophone{fullIn: RecordLimit, lostIn: time.Hour}}
	st.Booth = NewBooth(newShelf(t), func(id string) (Recorder, error) {
		if id == "broken" {
			return nil, core.Userf(nil, "This microphone is broken.")
		}
		st.mic.began = time.Now()
		return st.mic, nil
	}, func(u core.RecordingUpdate) {
		st.mu.Lock()
		defer st.mu.Unlock()
		st.news = append(st.news, u)
	})
	return st
}

func (st *studio) last() core.RecordingUpdate {
	st.mu.Lock()
	defer st.mu.Unlock()
	if len(st.news) == 0 {
		return core.RecordingUpdate{}
	}
	return st.news[len(st.news)-1]
}

func (st *studio) kept(t *testing.T) int {
	t.Helper()
	takes, err := st.shelf.Takes()
	if err != nil {
		t.Fatal(err)
	}
	return len(takes)
}

func TestRecord(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newStudio(t)
		wantMessage(t, st.Start("broken", "de"), "broken")
		if err := st.Start("", "de"); err != nil {
			t.Fatal(err)
		}
		wantMessage(t, st.Start("", "de"), "already running")
		time.Sleep(12*time.Second + time.Millisecond)
		synctest.Wait()
		if u := st.last(); !u.Active || u.Seconds < 11.8 || u.Level != 1 || !u.Loud || len(st.news) < 100 {
			t.Errorf("%+v, %d updates", u, len(st.news))
		}
		take, err := st.Stop()
		if err != nil || !take.Usable || take.Language != "de" || st.kept(t) != 1 || st.mic.stops != 1 {
			t.Error(take, err)
		}
		if u := st.last(); u.Active || u.Message != "" || u.Seconds < 11.8 || u.Level != 0 {
			t.Errorf("%+v", u)
		}
		_, err = st.Stop()
		wantMessage(t, err, "Nothing is being recorded")
		if err := errors.Join(st.Cancel(), st.Start("", "de"), st.Cancel()); err != nil || st.kept(t) != 1 || st.mic.stops != 2 {
			t.Error("cancelled:", err, st.kept(t))
		}
	})
}

// TestRecordingEndsByItself also has nobody there when it happens.
func TestRecordingEndsByItself(t *testing.T) {
	for what, change := range map[string]func(*fakeMicrophone){
		"stopped after 60": func(*fakeMicrophone) {},
		"disconnected":     func(m *fakeMicrophone) { m.lostIn = 20 * time.Second },
	} {
		synctest.Test(t, func(t *testing.T) {
			st := newStudio(t)
			change(st.mic)
			run := func() {
				t.Helper()
				if err := st.Start("", "de"); err != nil {
					t.Fatal(err)
				}
				time.Sleep(RecordLimit + time.Second)
				synctest.Wait()
			}
			run()
			if u := st.last(); u.Active || !strings.Contains(u.Message, what) || st.kept(t) != 1 {
				t.Errorf("%s: %+v", what, u)
			}
			if take, err := st.Stop(); err != nil || take.ID == "" {
				t.Error(take, err)
			}
			run()
			if err := st.Cancel(); err != nil || st.kept(t) != 1 {
				t.Error("cancelled too late, but not forgotten:", err)
			}
			run()
			run() // the one before was never asked for
			if st.kept(t) != 3 {
				t.Error(st.kept(t))
			}
			if !st.Leave() || st.Leave() || st.kept(t) != 3 {
				t.Error("leaving")
			}
		})
	}
}

func TestLeaveKeepsTheRecording(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		st := newStudio(t)
		if err := st.Start("", "de"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if !st.Leave() || st.kept(t) != 1 || st.mic.stops != 1 {
			t.Error("not kept")
		}
		st.mic.err = sound.ErrNoSound
		if err := st.Start("", "de"); err != nil {
			t.Fatal(err)
		}
		if _, err := st.Stop(); !errors.Is(err, sound.ErrNoSound) || st.kept(t) != 1 {
			t.Error(err)
		}
		st.mic.lostIn = time.Second
		if err := st.Start("", "de"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(2 * time.Second)
		synctest.Wait()
		if u := st.last(); u.Active || u.Message != "" {
			t.Errorf("nothing was kept, but it says %+v", u)
		}
	})
}

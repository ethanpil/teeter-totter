package synth

import (
	"errors"
	"io"
	"os"
	"syscall"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/lame"
	"github.com/ethanpil/teeter-totter/internal/sound"
)

// smallDisk is a file that cannot grow beyond a limit.
type smallDisk struct {
	*os.File
	limit int64
}

func (d smallDisk) Write(b []byte) (int, error) {
	at, err := d.Seek(0, io.SeekCurrent)
	if err != nil {
		return 0, err
	}
	if fits := d.limit - at; fits < int64(len(b)) {
		n, err := d.File.Write(b[:max(0, fits)])
		return n, errors.Join(err, syscall.ENOSPC)
	}
	return d.File.Write(b)
}

func TestFullDiskKeepsFinishedParts(t *testing.T) {
	for format, start := range map[string]func(f *os.File) (encoder, error){
		"wav": func(f *os.File) (encoder, error) { return sound.NewWAVWriter(smallDisk{f, 40_000}, labRate) },
		"mp3": func(f *os.File) (encoder, error) {
			return lame.NewWriter(smallDisk{f, 20_000}, lame.Options{SampleRate: labRate, Bitrate: 64})
		},
	} {
		t.Run(format, func(t *testing.T) {
			l := newLab(t)
			l.settings.KeepSections = false
			req := request("The first sentence is about this long. The second sentence is about this long. The third sentence is about this long. The fourth sentence is about this long.")
			req.Format = format
			p, err := l.newPlan(req)
			if err != nil {
				t.Fatal(err)
			}
			pr := newProgress(l.opt.Notify, core.JobUpdate{Model: p.spec.ID, Sections: len(p.sections)})
			rec, err := l.open(t.Context(), p, pr, 0, false)
			if err != nil {
				t.Fatal(err)
			}
			c, err := rec.newClip("full-disk-" + format)
			if err != nil {
				t.Fatal(err)
			}
			path := c.out.path
			if err := c.out.close(); err != nil {
				t.Fatal(err)
			}
			if c.out, err = create(path, labRate, start); err != nil {
				t.Fatal(err)
			}
			full := c.addSections(t.Context())
			if !errors.Is(full, syscall.ENOSPC) {
				t.Fatal("the disk did not fill up:", full)
			}
			made, err := c.save(full)
			if made == nil || !errors.Is(err, syscall.ENOSPC) {
				t.Fatalf("%+v %v", made, err)
			}
			if n := len(made.Sections); !made.Partial || n == 0 || n == len(p.sections) {
				t.Errorf("%+v", made)
			}
			near(t, "length", l.load(made.Path).Seconds(), made.Seconds, 0.2)
			if format == "wav" {
				checkSilences(t, made, l.load(made.Path))
				st, err := os.Stat(made.Path)
				if want := int64(44 + 2*samplesIn(made.Seconds, labRate)); err != nil || st.Size() != want {
					t.Errorf("half a section is still in the file: %v, want %d bytes, %v", st, want, err)
				}
			}
		})
	}
}

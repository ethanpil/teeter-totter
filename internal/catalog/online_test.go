package catalog

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	builtin "github.com/ethanpil/teeter-totter/catalog"
	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/download"
)

// TestOnline fetches one small voice from the real servers, stops half way and
// carries on. Set TT_ONLINE=1 to run it.
func TestOnline(t *testing.T) {
	if os.Getenv("TT_ONLINE") == "" {
		t.Skip("TT_ONLINE is not set")
	}
	dir := t.TempDir()
	c, _, err := Open(t.Context(), Options{
		Builtin: builtin.FS, ModelsDir: filepath.Join(dir, "models"), RecordFile: filepath.Join(dir, "verified.json"),
		UserDir: filepath.Join(dir, "none"), EngineExists: func(string) bool { return true },
	})
	if err != nil {
		t.Fatal(err)
	}
	moving, final := make(chan struct{}, 1000), make(chan core.DownloadUpdate, 2)
	m := download.New(func(u core.DownloadUpdate) {
		t.Logf("%+v", u)
		if u.Done > 1<<20 {
			moving <- struct{}{}
		}
		if u.State != "running" && u.State != "verifying" {
			final <- u
		}
	}, func(string) (uint64, error) { return 1 << 40, nil })
	defer m.Close()

	choice := core.Choice{Variant: "standard", Language: "nl-BE", Voice: "nl_BE-nathalie-x_low"}
	start := func() {
		job, err := c.Job("piper", choice)
		if err != nil {
			t.Fatal(err)
		}
		if err := m.Start(job); err != nil {
			t.Fatal(err)
		}
	}
	start()
	select {
	case <-moving:
	case <-time.After(3 * time.Minute):
		t.Fatal("nothing arrived")
	}
	m.Cancel("piper")
	t.Log("stopped:", <-final)
	start()
	if u := <-final; u.State != "done" {
		t.Fatalf("%+v", u)
	}
	if files, err := c.Missing(t.Context(), "piper", choice); err != nil || len(files) != 0 {
		t.Error(files, err)
	}
}

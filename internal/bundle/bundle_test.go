package bundle

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestInstalledLayouts(t *testing.T) {
	mac := filepath.Join("Teeter Totter.app", "Contents", "MacOS")
	for _, c := range []struct {
		goos, exeDir string
		libs, data   []string
	}{
		{"windows", "app", []string{"app"}, []string{"app"}},
		{"darwin", mac, []string{filepath.Join("Teeter Totter.app", "Contents", "Frameworks")}, []string{filepath.Join("Teeter Totter.app", "Contents", "Resources")}},
		{"linux", filepath.Join("usr", "bin"), []string{filepath.Join("usr", "bin"), filepath.Join("usr", "lib", "teeter-totter")}, []string{filepath.Join("usr", "bin"), filepath.Join("usr", "share", "teeter-totter")}},
	} {
		if got := libraryDirs(c.exeDir, c.goos); !slices.Equal(got, c.libs) {
			t.Errorf("%s libraries: %q", c.goos, got)
		}
		if got := dataDirs(c.exeDir, c.goos); !slices.Equal(got, c.data) {
			t.Errorf("%s data: %q", c.goos, got)
		}
	}
}

func TestFindInSourceTree(t *testing.T) {
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{"scripts", filepath.Join("third_party", "some data"), filepath.Join("internal", "x")} {
		if err := os.MkdirAll(filepath.Join(root, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "scripts", "native.sh"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Join(root, "internal", "x"))
	got, err := Data("some data")
	if want := filepath.Join(root, "third_party", "some data"); err != nil || got != want {
		t.Errorf("got %q, %v; want %q", got, err, want)
	}
	if _, err := Library("nothing.dll"); !errors.Is(err, ErrMissing) {
		t.Errorf("want ErrMissing, got %v", err)
	}
}

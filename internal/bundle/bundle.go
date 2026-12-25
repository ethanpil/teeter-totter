// Package bundle finds the files that ship with the app: shared libraries and
// data folders. It also finds them in a source tree, so that tests and
// development builds work after scripts/native.sh.
package bundle

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// ErrMissing is returned (wrapped) when a file is in none of the known places.
var ErrMissing = errors.New("not found")

// Library returns the absolute path of a shared library such as onnxruntime.dll.
func Library(name string) (string, error) {
	return find(name, libraryDirs, filepath.Join("third_party", runtime.GOOS+"_"+runtime.GOARCH, "runtime"))
}

// Data returns the absolute path of a data file or folder such as espeak-ng-data.
func Data(name string) (string, error) {
	return find(name, dataDirs, "third_party")
}

func find(name string, installed func(exeDir, goos string) []string, dev string) (string, error) {
	var dirs []string
	exe, err := executableDir()
	if err == nil {
		dirs = installed(exe, runtime.GOOS)
	}
	// Development trees come last, so an installed app never looks outside its folder.
	wd, wdErr := os.Getwd()
	for _, start := range []string{exe, wd} {
		if root := sourceRoot(start); root != "" {
			dirs = append(dirs, filepath.Join(root, dev))
		}
	}
	for _, d := range slices.Compact(dirs) {
		p := filepath.Join(d, name)
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}
	return "", errors.Join(fmt.Errorf("%s %w in %s", name, ErrMissing, strings.Join(dirs, ", ")), err, wdErr)
}

func executableDir() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(exe); err == nil {
		exe = real
	}
	return filepath.Dir(exe), nil
}

// libraryDirs lists where an installed app keeps shared libraries.
func libraryDirs(exeDir, goos string) []string {
	switch goos {
	case "darwin": // Teeter Totter.app/Contents/MacOS/<program>
		return []string{filepath.Join(filepath.Dir(exeDir), "Frameworks")}
	case "windows": // the folder Windows itself searches first
		return []string{exeDir}
	default:
		return []string{exeDir, filepath.Join(filepath.Dir(exeDir), "lib", "teeter-totter")}
	}
}

// dataDirs lists where an installed app keeps its data.
func dataDirs(exeDir, goos string) []string {
	switch goos {
	case "darwin":
		return []string{filepath.Join(filepath.Dir(exeDir), "Resources")}
	case "windows":
		return []string{exeDir}
	default:
		return []string{exeDir, filepath.Join(filepath.Dir(exeDir), "share", "teeter-totter")}
	}
}

// sourceRoot walks up from dir to the folder that holds scripts/native.sh.
func sourceRoot(dir string) string {
	for dir != "" {
		if _, err := os.Stat(filepath.Join(dir, "scripts", "native.sh")); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			return ""
		}
		dir = up
	}
	return ""
}

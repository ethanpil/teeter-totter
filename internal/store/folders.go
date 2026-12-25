package store

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
)

const appName = "Teeter Totter"

// resolveDataDir picks the data folder: the override, then "data" beside a
// no-install copy (marked by a file called portable.txt), then the per-user
// folder of the system.
func resolveDataDir(override string) (string, error) {
	if override != "" {
		return filepath.Abs(override)
	}
	if exe, err := os.Executable(); err == nil {
		dir := filepath.Dir(exe)
		if _, err := os.Stat(filepath.Join(dir, "portable.txt")); err == nil {
			return filepath.Join(dir, "data"), nil
		}
	}
	return userDataDir(runtime.GOOS, os.Getenv, os.UserHomeDir)
}

// userDataDir avoids os.UserConfigDir on Windows: that folder roams between
// computers, and models are gigabytes.
func userDataDir(goos string, env func(string) string, home func() (string, error)) (string, error) {
	if goos == "windows" {
		if dir := env("LOCALAPPDATA"); dir != "" {
			return filepath.Join(dir, appName), nil
		}
		return "", errors.New("%LOCALAPPDATA% is not set")
	}
	if goos != "darwin" {
		if dir := env("XDG_DATA_HOME"); filepath.IsAbs(dir) {
			return filepath.Join(dir, "teeter-totter"), nil
		}
	}
	h, err := home()
	if err != nil {
		return "", err
	}
	if goos == "darwin" {
		return filepath.Join(h, "Library", "Application Support", appName), nil
	}
	return filepath.Join(h, ".local", "share", "teeter-totter"), nil
}

// DefaultHistoryDir is a folder inside the user's Music folder, or Documents
// when there is no Music folder. It is not created here.
func DefaultHistoryDir() (string, error) {
	music, documents := mediaFolders()
	for _, dir := range []string{music, documents} {
		if st, err := os.Stat(dir); dir != "" && err == nil && st.IsDir() {
			return filepath.Join(dir, appName), nil
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, appName), nil
}

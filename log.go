package main

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"log/slog"
	"os"
	"runtime/debug"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

const maxLog = 2 << 20

// openLog sends the log to a file, and to the terminal when there is one. A
// large file becomes the only older one. Crashes are written there too. The file
// stays open, because the reason why the app stops is written last.
func openLog(path string) error {
	if st, err := os.Stat(path); err == nil && st.Size() > maxLog {
		if err := store.Rename(path, path+".old"); err != nil {
			slog.Warn("log not shortened", "error", err) // another copy may be using it
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return core.Userf(err, "Can't write to %s. Check its permissions.", path)
	}
	// The file comes first: a Windows program without a console cannot write to
	// the terminal, and the writer stops at the first error.
	slog.SetDefault(slog.New(slog.NewTextHandler(io.MultiWriter(f, os.Stderr), nil)))
	if err := debug.SetCrashOutput(f, debug.CrashOptions{}); err != nil {
		slog.Warn("crashes will not be in the log", "error", err)
	}
	return nil
}

// instanceSuffix lets a portable copy run beside an installed one.
func instanceSuffix(dataDir string) string {
	sum := sha256.Sum256([]byte(dataDir))
	return ".i" + hex.EncodeToString(sum[:4])
}

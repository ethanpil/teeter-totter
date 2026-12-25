// Package ort runs ONNX models. It wraps github.com/yalue/onnxruntime_go with
// what every engine of the app needs: finding the library, sensible options for
// old computers, cancelling a run, and tensors that carry over between runs.
package ort

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"

	onnx "github.com/yalue/onnxruntime_go"

	"github.com/ethanpil/teeter-totter/internal/bundle"
	"github.com/ethanpil/teeter-totter/internal/core"
)

var (
	initMu sync.Mutex
	loaded string // path of the library in use
)

// Init loads ONNX Runtime. libPath "" means the copy that ships with the app.
// Later calls do nothing, unless they name a different library, which is an error.
func Init(libPath string) error {
	initMu.Lock()
	defer initMu.Unlock()
	if loaded != "" && libPath == "" {
		return nil
	}
	path, err := locate(libPath)
	if err != nil {
		return core.Userf(err, "A part of Teeter Totter is missing (%s). Install the app again to repair it.", LibraryName())
	}
	if loaded == path {
		return nil
	}
	if loaded != "" {
		return fmt.Errorf("ort: already using %s, cannot switch to %s", loaded, path)
	}
	if err := loadLibrary(path); err != nil {
		return core.Userf(err, "The speech engine could not start. Install Teeter Totter again to repair it.")
	}
	loaded = path
	return nil
}

func locate(libPath string) (string, error) {
	if libPath == "" {
		return bundle.Library(LibraryName())
	}
	// Always absolute: Windows has an older onnxruntime.dll of its own in System32.
	path, err := filepath.Abs(libPath)
	if err != nil {
		return "", err
	}
	_, err = os.Stat(path)
	return path, err
}

func loadLibrary(path string) error {
	if err := preload(path); err != nil {
		return err
	}
	onnx.SetSharedLibraryPath(path)
	// Errors are returned anyway; printing them too would report every cancelled run.
	if err := onnx.InitializeEnvironment(onnx.WithLogLevelFatal()); err != nil {
		return err
	}
	// Microsoft's Windows build reports usage unless told not to.
	if err := onnx.DisableTelemetry(); err != nil {
		if e := onnx.DestroyEnvironment(); e != nil {
			err = fmt.Errorf("%w; %w", err, e)
		}
		return err
	}
	return nil
}

// LibraryName is the file name of ONNX Runtime on this system.
func LibraryName() string {
	switch runtime.GOOS {
	case "windows":
		return "onnxruntime.dll"
	case "darwin":
		return "libonnxruntime.dylib"
	}
	return "libonnxruntime.so"
}

// Version returns the version of the loaded library, or "" before Init.
func Version() string {
	initMu.Lock()
	defer initMu.Unlock()
	if loaded == "" {
		return ""
	}
	return onnx.GetVersion()
}

package ort

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// preload loads the library in such a way that Windows looks for the Visual C++
// runtime next to it first. A plain LoadLibrary, which onnxruntime_go uses, would
// look next to the program and then take whatever copy the system has, which may
// be missing or too old. Once loaded, the later call gets the same library.
func preload(path string) error {
	if _, err := windows.LoadLibraryEx(path, 0, windows.LOAD_WITH_ALTERED_SEARCH_PATH); err != nil {
		return fmt.Errorf("loading %s or the Visual C++ files it needs: %w", path, err)
	}
	return nil
}

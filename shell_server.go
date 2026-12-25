//go:build server

package main

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
)

// computer describes this computer. TT_MACHINE changes what a test wants to
// pretend, as JSON with some of the fields of core.Machine.
func computer() (core.Machine, error) {
	m, err := sysinfo.Machine()
	if pretended := os.Getenv("TT_MACHINE"); err == nil && pretended != "" {
		if err = json.Unmarshal([]byte(pretended), &m); err != nil {
			err = fmt.Errorf("TT_MACHINE: %w", err)
		}
	}
	return m, err
}

// dialogs answers with paths from the environment, set by the test.
type dialogs struct{ _ *application.App }

func (dialogs) Server() bool { return true }

func (dialogs) OpenFile(_, _, _ string) (string, error)    { return os.Getenv("TT_DIALOG_OPEN"), nil }
func (dialogs) SaveFile(_, _, _, _ string) (string, error) { return os.Getenv("TT_DIALOG_SAVE"), nil }
func (dialogs) PickFolder(_, _ string) (string, error)     { return os.Getenv("TT_DIALOG_FOLDER"), nil }

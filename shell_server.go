//go:build server

package main

import (
	"os"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// dialogs answers with paths from the environment, set by the test.
type dialogs struct{ _ *application.App }

func (dialogs) Server() bool { return true }

func (dialogs) OpenFile(_, _, _ string) (string, error)    { return os.Getenv("TT_DIALOG_OPEN"), nil }
func (dialogs) SaveFile(_, _, _, _ string) (string, error) { return os.Getenv("TT_DIALOG_SAVE"), nil }
func (dialogs) PickFolder(_, _ string) (string, error)     { return os.Getenv("TT_DIALOG_FOLDER"), nil }

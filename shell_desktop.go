//go:build !server

package main

import (
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"
)

type dialogs struct{ app *application.App }

func (dialogs) Server() bool { return false }

func (d dialogs) OpenFile(title, filter, pattern string) (string, error) {
	return cancelled(d.app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(true).CanChooseDirectories(false).
		AddFilter(filter, pattern).AttachToWindow(d.app.Window.Current()).PromptForSingleSelection())
}

func (d dialogs) SaveFile(title, suggested, filter, pattern string) (string, error) {
	path, err := cancelled(d.app.Dialog.SaveFileWithOptions(&application.SaveFileDialogOptions{
		Title: title, Filename: filepath.Base(suggested), CanCreateDirectories: true,
		Filters: []application.FileFilter{{DisplayName: filter, Pattern: pattern}},
		Window:  d.app.Window.Current(),
	}).PromptForSingleSelection())
	// Only Windows adds the extension of the filter.
	if ext := strings.TrimPrefix(pattern, "*"); path != "" && !strings.EqualFold(filepath.Ext(path), ext) {
		path += ext
	}
	return path, err
}

func (d dialogs) PickFolder(title, start string) (string, error) {
	return cancelled(d.app.Dialog.OpenFile().SetTitle(title).CanChooseFiles(false).CanChooseDirectories(true).
		CanCreateDirectories(true).SetDirectory(start).AttachToWindow(d.app.Window.Current()).PromptForSingleSelection())
}

// cancelled turns the error that Windows gives for a closed dialog into "", as
// on the other systems. The error is private to Wails, so only its text can be
// compared.
func cancelled(path string, err error) (string, error) {
	if err != nil && err.Error() == "cancelled by user" {
		return "", nil
	}
	return path, err
}

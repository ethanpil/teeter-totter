//go:build !server

package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/sysinfo"
)

func computer() (core.Machine, error) { return sysinfo.Machine() }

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
	if err != nil || path == "" {
		return "", err
	}
	return withExtension(path, strings.TrimPrefix(pattern, "*"))
}

// withExtension adds ext where the dialog did not: only Windows does. The dialog
// asked before replacing a file with the name as it was typed, not with this one.
func withExtension(path, ext string) (string, error) {
	if strings.EqualFold(filepath.Ext(path), ext) {
		return path, nil
	}
	path += ext
	if _, err := os.Lstat(path); err == nil {
		return "", core.Userf(nil, "There is already a file called %s. Choose another name.", filepath.Base(path))
	}
	return path, nil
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

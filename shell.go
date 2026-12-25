package main

import (
	"github.com/wailsapp/wails/v3/pkg/application"
)

// wailsShell does for the services what needs the window system. The dialogs
// differ between the desktop and the server build.
type wailsShell struct {
	dialogs
	app *application.App
}

func newShell(a *application.App) wailsShell { return wailsShell{dialogs{a}, a} }

func (s wailsShell) Emit(event string, data any)    { s.app.Event.Emit(event, data) }
func (s wailsShell) ShowInFolder(path string) error { return s.app.Env.OpenFileManager(path, true) }
func (s wailsShell) OpenFolder(path string) error   { return s.app.Env.OpenFileManager(path, false) }
func (s wailsShell) OpenURL(url string) error       { return s.app.Browser.OpenURL(url) }
func (s wailsShell) Dark() bool                     { return s.app.Env.IsDarkMode() }

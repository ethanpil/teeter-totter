package main

import (
	"errors"
	"io/fs"
	"log/slog"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/ethanpil/teeter-totter/internal/app"
	"github.com/ethanpil/teeter-totter/internal/store"
)

const (
	minWidth  = 960
	minHeight = 620
)

func openWindow(a *application.App, stateFile string) *application.WebviewWindow {
	place := loadPlace(stateFile)
	o := application.WebviewWindowOptions{
		Name:             "main",
		Title:            appName,
		URL:              "/",
		Width:            place.W,
		Height:           place.H,
		MinWidth:         minWidth,
		MinHeight:        minHeight,
		EnableFileDrop:   true,
		BackgroundColour: application.NewRGB(18, 20, 29),
		Permissions: map[application.PermissionType]application.Permission{
			application.PermissionMicrophone: application.PermissionAllow,
		},
		Windows: application.WindowsWindow{Theme: application.SystemDefault},
	}
	if place.Maximised {
		o.StartState = application.WindowStateMaximised
	}
	if place.Known {
		o.InitialPosition, o.X, o.Y = application.WindowXY, place.X, place.Y
	}
	w := a.Window.NewWithOptions(o)
	rememberPlace(a, w, stateFile, place)
	w.OnWindowEvent(events.Common.WindowFilesDropped, func(e *application.WindowEvent) {
		dropped := app.FilesDropped{Files: e.Context().DroppedFiles()}
		if t := e.Context().DropTargetDetails(); t != nil {
			dropped.Target = t.ElementID
		}
		a.Event.Emit(app.EventDropped, dropped)
	})
	return w
}

// place is where the window was, without the maximised state.
type place struct {
	X         int  `json:"x"`
	Y         int  `json:"y"`
	W         int  `json:"w"`
	H         int  `json:"h"`
	Known     bool `json:"known"` // X and Y are set
	Maximised bool `json:"maximised"`
}

func loadPlace(path string) place {
	standard := place{W: 1280, H: 800}
	var p place
	if err := store.ReadJSON(path, &p); err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			slog.Warn("window position forgotten", "error", err)
		}
		return standard
	}
	const huge = 20000
	if p.W < minWidth || p.H < minHeight || p.W > huge || p.H > huge {
		return standard
	}
	return p
}

// rememberPlace saves the place half a second after the last change, and when
// the window closes.
func rememberPlace(a *application.App, w *application.WebviewWindow, path string, p place) {
	var mu sync.Mutex
	save := func() {
		mu.Lock()
		defer mu.Unlock()
		if err := store.WriteJSON(path, p); err != nil {
			slog.Warn("window position not saved", "error", err)
		}
	}
	later := time.AfterFunc(time.Hour, save)
	later.Stop()
	changed := func(*application.WindowEvent) {
		if w.IsMinimised() || w.IsFullscreen() {
			return
		}
		maximised, b := w.IsMaximised(), w.Bounds()
		mu.Lock()
		defer mu.Unlock()
		p.Maximised = maximised
		if !maximised && b.Width > 0 && b.Height > 0 {
			p.X, p.Y, p.W, p.H, p.Known = b.X, b.Y, b.Width, b.Height, true
		}
		later.Reset(500 * time.Millisecond)
	}
	for _, e := range []events.WindowEventType{
		events.Common.WindowDidMove, events.Common.WindowDidResize, events.Common.WindowMaximise, events.Common.WindowUnMaximise,
	} {
		w.OnWindowEvent(e, changed)
	}
	w.RegisterHook(events.Common.WindowClosing, func(*application.WindowEvent) {
		later.Stop()
		save()
	})
	known := p.Known
	w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		if known && !reachable(a.Screen.GetAll(), w.Bounds()) {
			w.Center()
		}
	})
}

// reachable reports whether enough of the title bar is on a screen to drag the
// window. The screen it was on may have been unplugged.
func reachable(screens []*application.Screen, b application.Rect) bool {
	const width, height, above = 100, 40, 8 // Windows lets the edge stick out a little
	for _, s := range screens {
		a := s.WorkArea
		visible := min(b.X+b.Width, a.X+a.Width) - max(b.X, a.X)
		if visible >= width && b.Y >= a.Y-above && b.Y+height <= a.Y+a.Height {
			return true
		}
	}
	return len(screens) == 0
}

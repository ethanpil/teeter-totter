package main

import (
	"errors"
	"io/fs"
	"log/slog"
	"sync"
	"sync/atomic"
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
	w := a.Window.NewWithOptions(windowOptions(place))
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

// windowOptions opens the window at its normal place, also when it was
// maximised: Wails would maximise it first and then move it, which leaves a part
// of it off the screen. See arrange.
func windowOptions(p place) application.WebviewWindowOptions {
	o := application.WebviewWindowOptions{
		Name:             "main",
		Title:            appName,
		URL:              "/",
		Width:            p.W,
		Height:           p.H,
		MinWidth:         minWidth,
		MinHeight:        minHeight,
		EnableFileDrop:   true,
		BackgroundColour: application.NewRGB(18, 20, 29),
		Permissions: map[application.PermissionType]application.Permission{
			application.PermissionMicrophone: application.PermissionAllow,
		},
		Windows: application.WindowsWindow{Theme: application.SystemDefault},
	}
	if p.Known {
		o.InitialPosition, o.X, o.Y = application.WindowXY, p.X, p.Y
	}
	return o
}

// arrange finishes the placing of a window that is open.
func arrange(w application.Window, screens []*application.Screen, p place) {
	if p.Known && !reachable(screens, w.Bounds()) {
		w.Center()
	}
	if p.Maximised {
		w.Maximise()
		// Maximise also lifts the smallest size, and the green button of a Mac
		// would not bring it back.
		w.EnableSizeConstraints()
	}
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
	start := p
	var arranged atomic.Bool
	changed := func(*application.WindowEvent) {
		if !arranged.Load() || w.IsMinimised() || w.IsFullscreen() {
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
	w.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		if !arranged.Swap(true) { // the page may be loaded again
			arrange(w, a.Screen.GetAll(), start)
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

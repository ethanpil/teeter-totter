// Teeter Totter is a desktop app to try out text to speech models.
//
// The same main serves the desktop app and, with -tags server, a build that is
// tested in an ordinary browser.
package main

import (
	"embed"
	"encoding/binary"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"os"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/ethanpil/teeter-totter/internal/app"
	"github.com/ethanpil/teeter-totter/internal/core"
	"github.com/ethanpil/teeter-totter/internal/store"
)

//go:embed all:frontend/dist
var assets embed.FS

// version is set by the release build: -ldflags "-X main.version=0.1.0-beta.1"
var version = "dev"

const (
	appName = "Teeter Totter"
	appID   = "io.github.ethanpil.TeeterTotter"
)

func init() {
	// The bindings generator reads these calls to type the events in
	// TypeScript, so they need constants and must stand directly in init.
	application.RegisterEvent[core.JobUpdate](app.EventJob)
	application.RegisterEvent[core.DownloadUpdate](app.EventDownload)
	application.RegisterEvent[string](app.EventModels)
	application.RegisterEvent[app.MoveProgress](app.EventMoving)
	application.RegisterEvent[string](app.EventHistory)
	application.RegisterEvent[string](app.EventVoices)
	application.RegisterEvent[core.RecordingUpdate](app.EventRecording)
	application.RegisterEvent[core.Machine](app.EventMachine)
	application.RegisterEvent[bool](app.EventDark)
	application.RegisterEvent[app.FilesDropped](app.EventDropped)
}

func main() {
	dataDir := flag.String("data", "", "use this data `folder`")
	showVersion := flag.Bool("version", false, "print the version and exit")
	selfTest := flag.Bool("self-test", false, "check that all parts of this copy work, then exit")
	flag.Parse()

	var err error
	switch {
	case *showVersion:
		fmt.Println(version)
	case *selfTest:
		err = runSelfTest()
	default:
		if err = run(*dataDir); err != nil {
			alert("Couldn't start Teeter Totter", sentence(err))
		}
	}
	if err != nil {
		slog.Error("stopped", "error", err)
		os.Exit(1)
	}
}

// sentence is what people read of an error. The log has all of it.
func sentence(err error) string {
	var known *core.UserError
	if errors.As(err, &known) {
		return known.Message
	}
	return err.Error()
}

// errorForPage hands the page the sentence of an error, also when the error is
// wrapped or joined with others. Without it the page would only see that
// something failed. It returns nil when there is no sentence.
func errorForPage(err error) []byte {
	var known *core.UserError
	if !errors.As(err, &known) {
		return nil
	}
	b, err := json.Marshal(struct{ Message string }{known.Message})
	if err != nil {
		return nil
	}
	return b
}

func runSelfTest() error {
	if _, err := assets.ReadFile("frontend/dist/index.html"); err != nil {
		return err
	}
	report, err := app.SelfTest()
	fmt.Println("Teeter Totter", version, runtime.GOOS, runtime.GOARCH)
	fmt.Print(report)
	return err
}

func run(dataDir string) error {
	if err := checkWebView(); err != nil {
		return err
	}
	data, warnings, err := store.Open(dataDir)
	if err != nil {
		return err
	}
	closeLog, err := openLog(data.Path("log.txt"))
	if err != nil {
		return err
	}
	defer closeLog()
	slog.Info("start", "version", version, "os", runtime.GOOS, "arch", runtime.GOARCH, "data", data.Dir())
	for _, w := range warnings {
		slog.Warn("data folder", "problem", w)
	}

	var services *app.App // set before the window opens
	var window *application.WebviewWindow
	wails := application.New(application.Options{
		Name:        appName,
		Description: "Text to speech playground",
		Logger:      slog.Default(),
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
			Middleware: func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					services.Media(next).ServeHTTP(w, r)
				})
			},
			DisableLogging: true,
		},
		Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
		// The default folder is copied between computers in company networks.
		Windows: application.WindowsOptions{WebviewUserDataPath: data.Path("webview")},
		Linux:   application.LinuxOptions{ApplicationID: appID},
		// Ends this process when another one uses the same data folder.
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: appID + instanceSuffix(data.Dir()),
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				if window != nil {
					window.UnMinimise() // Restore would also undo a maximised window
					window.Show()
					window.Focus()
				}
			},
		},
		Server: application.ServerOptions{
			Host: "127.0.0.1", Port: 8080, WriteTimeout: 10 * time.Minute,
			// Spare connections of a browser count as busy for 5 seconds.
			ShutdownTimeout: 8 * time.Second,
		},
		OnShutdown: func() {
			if services != nil {
				services.Close()
			}
			slog.Info("closed")
		},
	})
	services, err = app.New(app.Options{Store: data, Shell: newShell(wails), Version: version, Machine: computer})
	if err != nil {
		return err
	}
	options := application.ServiceOptions{MarshalError: errorForPage}
	for _, s := range []application.Service{
		application.NewServiceWithOptions(services.Models, options),
		application.NewServiceWithOptions(services.Synth, options),
		application.NewServiceWithOptions(services.History, options),
		application.NewServiceWithOptions(services.Voices, options),
		application.NewServiceWithOptions(services.Presets, options),
		application.NewServiceWithOptions(services.Settings, options),
		application.NewServiceWithOptions(services.System, options),
	} {
		wails.RegisterService(s)
	}
	wails.HandleStream("levels", func(c *application.StreamConn) {
		services.PageLoaded() // each page opens this stream once, at its start
		streamLevels(c, services.Level)
	})

	window = openWindow(wails, data.Path("window.json"))
	wails.Event.OnApplicationEvent(events.Common.ThemeChanged, func(*application.ApplicationEvent) {
		wails.Event.Emit(app.EventDark, wails.Env.IsDarkMode())
	})
	return wails.Run()
}

// streamLevels sends the position and the peak of the live sound 25 times a
// second while there is any.
func streamLevels(c *application.StreamConn, level func() (seconds, peak float64, on bool)) {
	defer c.Close()
	tick := time.NewTicker(40 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-c.Context().Done():
			return
		case <-tick.C:
		}
		seconds, peak, on := level()
		if !on {
			continue
		}
		b := make([]byte, 0, 8) // new each time: TrySend keeps it
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(seconds)))
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(float32(peak)))
		// A full stream means that the page is busy; it can do without this one.
		if err := c.TrySend(b); err != nil && !errors.Is(err, application.ErrStreamFull) {
			return
		}
	}
}

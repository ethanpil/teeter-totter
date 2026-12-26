//go:build !server

package main

import (
	"errors"
	"os/exec"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"

	"github.com/ethanpil/teeter-totter/internal/core"
)

// checkWebView looks for the WebView2 runtime. Without it Wails would show an
// empty window. The installer adds it, so this is for the portable copy.
func checkWebView() error {
	const key = `Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}`
	for _, place := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\` + key},
		{registry.LOCAL_MACHINE, `SOFTWARE\` + key},
		{registry.CURRENT_USER, `Software\` + key},
	} {
		if installed(place.root, place.path) {
			return nil
		}
	}
	const (
		download = "https://go.microsoft.com/fwlink/p/?LinkId=2124703" // Microsoft's installer
		yes      = 6
	)
	missing := core.Userf(nil, "Install Microsoft Edge WebView2, then open Teeter Totter again")
	if messageBox(appName, "Teeter Totter needs Microsoft Edge WebView2.\n\nDownload it from Microsoft?",
		windows.MB_YESNO|windows.MB_ICONINFORMATION) == yes {
		return errors.Join(missing, exec.Command("rundll32", "url.dll,FileProtocolHandler", download).Start())
	}
	return missing
}

func installed(root registry.Key, path string) bool {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	version, _, err := k.GetStringValue("pv")
	return err == nil && version != "" && version != "0.0.0.0"
}

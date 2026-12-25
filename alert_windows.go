package main

import (
	"log/slog"

	"golang.org/x/sys/windows"
)

// alert shows a message before there is a window.
func alert(title, text string) { messageBox(title, text, windows.MB_OK|windows.MB_ICONERROR) }

// messageBox returns the number of the chosen button, or 0.
func messageBox(title, text string, style uint32) int32 {
	t, errT := windows.UTF16PtrFromString(title)
	b, errB := windows.UTF16PtrFromString(text)
	if errT != nil || errB != nil {
		return 0
	}
	chosen, err := windows.MessageBox(0, b, t, style)
	if err != nil {
		slog.Error("message not shown", "error", err)
	}
	return chosen
}

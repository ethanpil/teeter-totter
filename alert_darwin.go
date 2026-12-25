package main

import (
	"log/slog"
	"os/exec"
)

// alert shows a message before there is a window.
func alert(title, text string) {
	err := exec.Command("/usr/bin/osascript", "-e", "on run argv",
		"-e", "display alert (item 1 of argv) message (item 2 of argv) as critical", "-e", "end run", title, text).Run()
	if err != nil {
		slog.Error("message not shown", "error", err)
	}
}

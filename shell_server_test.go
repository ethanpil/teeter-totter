//go:build server

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestFailedStartIsInTheLog starts this test again as the app.
func TestFailedStartIsInTheLog(t *testing.T) {
	if os.Getenv("TT_MACHINE") != "" {
		os.Args = []string{"teeter-totter", "-data", os.Getenv("TT_DATA")}
		main()
		return
	}
	dir := t.TempDir()
	app := exec.Command(os.Args[0], "-test.run", t.Name())
	app.Env = append(os.Environ(), "TT_MACHINE=broken", "TT_DATA="+dir)
	out, err := app.CombinedOutput()
	if err == nil {
		t.Fatalf("it started: %s", out)
	}
	log, err := os.ReadFile(filepath.Join(dir, "log.txt"))
	if err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"log": string(log), "terminal": string(out)} {
		if !strings.Contains(text, "msg=stopped") || !strings.Contains(text, "TT_MACHINE") {
			t.Errorf("the reason is not in the %s: %s", name, text)
		}
	}
}

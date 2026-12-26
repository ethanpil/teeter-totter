package main

import (
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/ethanpil/teeter-totter/internal/core"
)

func TestErrorForPage(t *testing.T) {
	known := core.Userf(os.ErrNotExist, "Can't find the folder.")
	tests := map[string]struct {
		err  error
		want string
	}{
		"plain":   {known, `{"Message":"Can't find the folder."}`},
		"wrapped": {fmt.Errorf("moving: %w", known), `{"Message":"Can't find the folder."}`},
		"joined":  {errors.Join(known, errors.New("undo failed")), `{"Message":"Can't find the folder."}`},
		"unknown": {os.ErrNotExist, ""},
	}
	for name, tt := range tests {
		if got := string(errorForPage(tt.err)); got != tt.want {
			t.Errorf("%s: got %s, want %s", name, got, tt.want)
		}
	}
}

//go:build cgo

package sound

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework AVFoundation -framework Foundation
int tt_microphone_status(void);
void tt_request_microphone(void);
*/
import "C"

import (
	"context"
	"time"
)

// MicrophoneSettings opens the page of the system settings for the microphone.
const MicrophoneSettings = "x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone"

// MicrophonePermission returns the current state without asking.
func MicrophonePermission() Permission {
	switch C.tt_microphone_status() { // AVAuthorizationStatus
	case 0:
		return PermissionAsk
	case 3:
		return PermissionGranted
	}
	return PermissionDenied // by the user or by the administrator
}

// RequestMicrophone shows the system's question, if it has not been answered yet,
// and waits for the answer. The app must be a bundle whose Info.plist has
// NSMicrophoneUsageDescription; otherwise macOS ends the process.
func RequestMicrophone(ctx context.Context) Permission {
	if p := MicrophonePermission(); p != PermissionAsk {
		return p
	}
	C.tt_request_microphone()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			if p := MicrophonePermission(); p != PermissionAsk {
				return p
			}
		case <-ctx.Done():
			return PermissionAsk
		}
	}
}

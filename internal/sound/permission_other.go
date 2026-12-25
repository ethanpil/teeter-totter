//go:build !darwin && !windows

package sound

import "context"

// MicrophoneSettings is empty: there is no such page.
const MicrophoneSettings = ""

// MicrophonePermission cannot tell on this system.
func MicrophonePermission() Permission { return PermissionUnknown }

// RequestMicrophone returns the current state.
func RequestMicrophone(context.Context) Permission { return MicrophonePermission() }

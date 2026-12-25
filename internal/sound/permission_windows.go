package sound

import (
	"context"

	"golang.org/x/sys/windows/registry"
)

// MicrophoneSettings opens the page of the system settings for the microphone.
const MicrophoneSettings = "ms-settings:privacy-microphone"

// MicrophonePermission reads the switches of the Windows privacy settings: for
// the whole computer, for this user, and for desktop apps. Windows never asks;
// when one of them is off, recording gives silence or an error.
func MicrophonePermission() Permission {
	const store = `Software\Microsoft\Windows\CurrentVersion\CapabilityAccessManager\ConsentStore\microphone`
	result := PermissionUnknown
	for _, place := range []struct {
		root registry.Key
		path string
	}{
		{registry.LOCAL_MACHINE, store},
		{registry.CURRENT_USER, store},
		{registry.CURRENT_USER, store + `\NonPackaged`},
	} {
		switch consent(place.root, place.path) {
		case "Deny":
			return PermissionDenied
		case "Allow":
			result = PermissionGranted
		}
	}
	return result
}

func consent(root registry.Key, path string) string {
	k, err := registry.OpenKey(root, path, registry.QUERY_VALUE)
	if err != nil {
		return "" // older versions of Windows 10 do not have all of them
	}
	defer k.Close()
	v, _, err := k.GetStringValue("Value")
	if err != nil {
		return ""
	}
	return v
}

// RequestMicrophone returns the current state: Windows has no question to show.
func RequestMicrophone(context.Context) Permission { return MicrophonePermission() }

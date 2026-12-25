package sound

// Permission says whether this app may use the microphone.
type Permission string

const (
	PermissionGranted Permission = "granted"
	PermissionDenied  Permission = "denied"
	PermissionAsk     Permission = "ask"     // the system will ask at the first use
	PermissionUnknown Permission = "unknown" // the system does not say; try to record
)

package sysinfo

import "runtime/debug"

// ReleaseMemory gives memory that is no longer used back to the system.
func ReleaseMemory() {
	debug.FreeOSMemory()
	trimHeap()
}

//go:build linux && cgo

package sysinfo

/*
#include <malloc.h>

static void tt_trim(void) {
#ifdef __GLIBC__
	malloc_trim(0);
#endif
}
*/
import "C"

// trimHeap is for the memory of the native libraries. After a large model, glibc
// would keep hundreds of megabytes for later.
func trimHeap() { C.tt_trim() }

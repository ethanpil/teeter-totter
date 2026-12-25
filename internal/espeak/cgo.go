package espeak

// Go does not notice when a static library changes. Raise TT_NATIVE when
// scripts/native.sh starts to build a different espeak-ng.

/*
#cgo CFLAGS: -DTT_NATIVE=1 -DLIBESPEAK_NG_EXPORT=1
#cgo linux,amd64 CFLAGS: -I${SRCDIR}/../../third_party/linux_amd64/include
#cgo linux,amd64 LDFLAGS: -L${SRCDIR}/../../third_party/linux_amd64/lib -lespeak-ng -lm
#cgo windows,amd64 CFLAGS: -I${SRCDIR}/../../third_party/windows_amd64/include
#cgo windows,amd64 LDFLAGS: -L${SRCDIR}/../../third_party/windows_amd64/lib -lespeak-ng -ladvapi32 -lws2_32
#cgo darwin,amd64 CFLAGS: -I${SRCDIR}/../../third_party/darwin_amd64/include
#cgo darwin,amd64 LDFLAGS: -L${SRCDIR}/../../third_party/darwin_amd64/lib -lespeak-ng
#cgo darwin,arm64 CFLAGS: -I${SRCDIR}/../../third_party/darwin_arm64/include
#cgo darwin,arm64 LDFLAGS: -L${SRCDIR}/../../third_party/darwin_arm64/lib -lespeak-ng
*/
import "C"

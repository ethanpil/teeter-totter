//go:build !windows

package store

import (
	"errors"
	"syscall"
)

// IsDiskFull reports whether a write failed for lack of space.
func IsDiskFull(err error) bool {
	return errors.Is(err, syscall.ENOSPC) || errors.Is(err, syscall.EDQUOT)
}

func isReadOnly(err error) bool { return errors.Is(err, syscall.EROFS) }

func inUse(error) bool { return false }

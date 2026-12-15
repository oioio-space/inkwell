//go:build windows

package filelock

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows"
)

// TryLock takes the exclusive lock of the first byte of f without waiting:
// LockFileEx(LOCKFILE_EXCLUSIVE_LOCK|LOCKFILE_FAIL_IMMEDIATELY). It returns nil, an error wrapping
// [ErrHeld] or [ErrNoLock], or another error. The system releases it when the handle closes or
// the process ends. Run natively at PL1.
func TryLock(f *os.File) error {
	var ol windows.Overlapped
	return lockError(windows.LockFileEx(windows.Handle(f.Fd()), windows.LOCKFILE_EXCLUSIVE_LOCK|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &ol))
}

// lockError maps the error of LockFileEx. A share without byte-range locks answers
// ERROR_INVALID_FUNCTION (WSL's 9P share, Realm Core RCORE-977; rustc's Windows flock reads it
// the same): like ERROR_NOT_SUPPORTED, it fails closed, never « held ».
func lockError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, windows.ERROR_LOCK_VIOLATION):
		return ErrHeld
	case errors.Is(err, windows.ERROR_NOT_SUPPORTED), errors.Is(err, windows.ERROR_INVALID_FUNCTION):
		return fmt.Errorf("%w: %w", ErrNoLock, err)
	}
	return fmt.Errorf("filelock: %w", err)
}

//go:build windows

package filelock

import (
	"errors"
	"testing"

	"golang.org/x/sys/windows"
)

// TestLockErrorWindows: LockFileEx's answers map as flock's do. A share without byte-range locks
// (ERROR_INVALID_FUNCTION, WSL's 9P share) and ERROR_NOT_SUPPORTED fail closed with ErrNoLock,
// never ErrHeld; a lock violation is ErrHeld; anything else is neither. Compiled by FM1b-2a's
// gate, run natively at PL1.
func TestLockErrorWindows(t *testing.T) {
	for _, tt := range []struct {
		in   error
		want error
	}{
		{nil, nil},
		{windows.ERROR_LOCK_VIOLATION, ErrHeld},
		{windows.ERROR_INVALID_FUNCTION, ErrNoLock},
		{windows.ERROR_NOT_SUPPORTED, ErrNoLock},
	} {
		if got := lockError(tt.in); !errors.Is(got, tt.want) || (tt.want == nil) != (got == nil) {
			t.Errorf("lockError(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
	for _, in := range []error{windows.ERROR_INVALID_FUNCTION, windows.ERROR_NOT_SUPPORTED} {
		if got := lockError(in); errors.Is(got, ErrHeld) {
			t.Errorf("lockError(%v) = %v, also ErrHeld", in, got)
		}
	}
	if got := lockError(windows.ERROR_ACCESS_DENIED); got == nil || errors.Is(got, ErrNoLock) || errors.Is(got, ErrHeld) {
		t.Errorf("lockError(ERROR_ACCESS_DENIED) = %v, want another error", got)
	}
}

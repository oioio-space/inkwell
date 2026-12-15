//go:build unix

package filelock

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// TryLock takes the exclusive lock of f without waiting: flock(LOCK_EX|LOCK_NB). It returns nil,
// an error wrapping [ErrHeld] or [ErrNoLock], or another error. The kernel releases the lock when
// the last descriptor of f closes, a crash included; Go opens every file close-on-exec, so a child
// process never inherits it.
func TryLock(f *os.File) error {
	raw, err := f.SyscallConn()
	if err != nil {
		return fmt.Errorf("filelock: %w", err)
	}
	var lerr error
	if err := raw.Control(func(fd uintptr) { lerr = unix.Flock(int(fd), unix.LOCK_EX|unix.LOCK_NB) }); err != nil {
		return fmt.Errorf("filelock: %w", err)
	}
	return lockError(lerr)
}

// lockError maps the error of flock: held by another open file, impossible on this file system
// (fail closed), or another failure.
func lockError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, unix.EWOULDBLOCK):
		return ErrHeld
	case errors.Is(err, unix.ENOLCK), errors.Is(err, unix.EOPNOTSUPP):
		return fmt.Errorf("%w: %w", ErrNoLock, err)
	}
	return fmt.Errorf("filelock: %w", err)
}

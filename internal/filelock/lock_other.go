//go:build !unix && !windows

package filelock

import "os"

// TryLock cannot lock on this platform: it fails closed with [ErrNoLock].
func TryLock(*os.File) error { return ErrNoLock }

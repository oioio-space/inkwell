// Package filelock takes an exclusive, non-blocking kernel lock on an open file: flock(LOCK_EX |
// LOCK_NB) on Linux and macOS, LockFileEx(LOCKFILE_EXCLUSIVE_LOCK | LOCKFILE_FAIL_IMMEDIATELY) on
// Windows. The lock belongs to the open file, so two opens of one file conflict even in one
// process, and the kernel releases it when the file is closed or its process ends, a crash
// included. It is how one process claims a profile (package instance, ADR 0037) or a project
// folder (package project, its lease).
//
//	f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o600)
//	...
//	switch err := filelock.TryLock(f); {
//	case errors.Is(err, filelock.ErrHeld): // another open file holds it
//	case errors.Is(err, filelock.ErrNoLock): // the file system refuses locks: fail closed
//	case err != nil: // another failure
//	}
//
// Keep f open for as long as the lock must hold.
package filelock

import "errors"

var (
	// ErrHeld means another open file, in this process or another, holds the lock.
	ErrHeld = errors.New("filelock: lock held")
	// ErrNoLock means the file system cannot lock the file (ENOLCK, EOPNOTSUPP; on Windows
	// ERROR_NOT_SUPPORTED and ERROR_INVALID_FUNCTION): the caller must not go on unlocked.
	ErrNoLock = errors.New("filelock: the file system cannot lock the file")
)

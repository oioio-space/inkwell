package project

import (
	"errors"
	"fmt"
	"os"

	"github.com/oioio-space/inkwell/internal/filelock"
)

// leaseFile is the file of .inkwell/ whose kernel lock makes one process the only writer of a
// project's private state (the records and their swap marks, the swap folder, the store): spec
// §14 point 8, « Un seul processus par projet ».
const leaseFile = "lease"

// takeLease opens .inkwell/lease of ink and takes its exclusive lock without waiting, before any
// record is read or written, then checks that the locked file is still the one at the path: a file
// replaced between the open and the lock is another opener's, so [ErrProjectBusy]. Held elsewhere:
// [ErrProjectBusy]. A file system that refuses locks: an error wrapping [filelock.ErrNoLock] (fail
// closed). lock is [filelock.TryLock] or a test's. The caller keeps the file open for as long as
// the project is open.
func takeLease(ink *os.Root, h *projHooks, lock func(*os.File) error) (*os.File, error) {
	h.run(func(h *projHooks) func() { return h.beforeLease })
	f, err := ink.OpenFile(leaseFile, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("project: open the lease: %w", err)
	}
	h.run(func(h *projHooks) func() { return h.leaseOpened })
	err = lock(f)
	if err == nil {
		err = sameLease(ink, f)
	}
	if err != nil {
		_ = f.Close()
		if errors.Is(err, filelock.ErrHeld) {
			return nil, fmt.Errorf("%w: %w", ErrProjectBusy, err)
		}
		return nil, fmt.Errorf("project: lock the lease: %w", err)
	}
	return f, nil
}

// errLeaseMoved says the locked lease file is no longer the one at .inkwell/lease.
var errLeaseMoved = errors.New("project: the lease file is not the one at its path")

// sameLease checks that f is the file at .inkwell/lease of ink (device and inode, or volume and
// file index): a lock on a file that left the path locks nothing another opener sees.
func sameLease(ink *os.Root, f *os.File) error {
	held, err := f.Stat()
	if err != nil {
		return err
	}
	at, err := ink.Lstat(leaseFile)
	if err != nil || !os.SameFile(held, at) {
		return fmt.Errorf("%w: %w", ErrProjectBusy, errors.Join(errLeaseMoved, err))
	}
	return nil
}

// checkLeaseLocked answers [ErrLeaseLost] once the held lease file is no longer the one at
// .inkwell/lease (a program replaced it; a later opener locks the new one): from then on the
// project writes nothing more. It runs once per write ([Project.writeEntry], before any mark) and
// once per settlement. The caller holds p.mu.
func (p *Project) checkLeaseLocked() error {
	if !p.leaseLost && sameLease(p.inkwell, p.lease) != nil {
		p.leaseLost = true
	}
	if p.leaseLost {
		return ErrLeaseLost
	}
	return nil
}

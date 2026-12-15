//go:build linux || darwin

package project

import (
	"errors"
	"io/fs"
	"syscall"

	"golang.org/x/sys/unix"
)

// oNoFollow makes an open fail on a symbolic link instead of following it.
const oNoFollow = syscall.O_NOFOLLOW

// oNonBlock makes an open of a fifo return at once instead of waiting for a writer.
const oNonBlock = syscall.O_NONBLOCK

// exchangeNative swaps src and dst, both relative to the project folder and both existing, in one
// system call (exchangeSys), through descriptors of their two folders opened inside the project.
func (p *Project) exchangeNative(src, dst string) error {
	return exchangeErr(p.betweenDirs(src, dst, exchangeSys))
}

// unsupported reports whether err is a system's answer that the file system cannot do the call
// (an exchange, a rename without replacement): the caller falls back.
func unsupported(err error) bool {
	switch {
	case errors.Is(err, unix.EINVAL), errors.Is(err, unix.ENOSYS),
		errors.Is(err, unix.ENOTSUP), errors.Is(err, unix.EOPNOTSUPP):
		return true
	}
	return false
}

// exchangeErr names the outcome of an exchange: [errNoNative] where the file system cannot
// exchange (the fallback runs), [fs.ErrNotExist] when a name is gone (deleted since the recheck:
// published without replacement), [ErrNoSafeReplace] across two mounts, anything else returned.
func exchangeErr(err error) error {
	switch {
	case err == nil:
		return nil
	case unsupported(err):
		return errNoNative
	case errors.Is(err, unix.ENOENT):
		return fs.ErrNotExist
	case errors.Is(err, unix.EXDEV):
		return errors.Join(ErrNoSafeReplace, err)
	}
	return err
}

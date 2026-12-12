//go:build linux

package p2p

import (
	"syscall"

	"golang.org/x/sys/unix"
)

// forceBuffer sets a socket buffer past the sysctl ceiling; it needs
// CAP_NET_ADMIN and the caller ignores its error.
func forceBuffer(raw syscall.RawConn, send bool) error {
	opt := unix.SO_RCVBUFFORCE
	if send {
		opt = unix.SO_SNDBUFFORCE
	}
	var serr error
	if err := raw.Control(func(fd uintptr) {
		serr = unix.SetsockoptInt(int(fd), unix.SOL_SOCKET, opt, quicBufferWant)
	}); err != nil {
		return err
	}
	return serr
}

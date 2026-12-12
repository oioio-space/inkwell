//go:build unix && !linux

package p2p

import "syscall"

// forceBuffer does nothing: only Linux has the *BUFFORCE socket options.
func forceBuffer(syscall.RawConn, bool) error { return nil }

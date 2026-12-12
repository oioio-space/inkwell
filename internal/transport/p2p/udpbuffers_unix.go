//go:build unix

package p2p

import (
	"net"
	"syscall"

	"golang.org/x/sys/unix"
)

// probeUDPBuffers returns the receive and send buffer sizes the kernel grants a
// loopback UDP socket that asks for quicBufferWant, following quic-go's
// sequence (sys_conn_buffers.go): set, read back, and on a shortfall force
// (Linux only) and read again. Sizes are those the kernel reports, as quic-go
// compares them. ok is false when the sizes cannot be read.
func probeUDPBuffers() (recv, send int, ok bool) {
	c, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		return 0, 0, false
	}
	defer func() { _ = c.Close() }() // a probe socket: nothing was written, nothing to lose
	raw, err := c.SyscallConn()
	if err != nil {
		return 0, 0, false
	}
	recv, err = grantedBuffer(raw, false, c.SetReadBuffer)
	if err != nil {
		return 0, 0, false
	}
	send, err = grantedBuffer(raw, true, c.SetWriteBuffer)
	if err != nil {
		return 0, 0, false
	}
	return recv, send, true
}

// grantedBuffer asks for quicBufferWant through set, then through the force
// option when still short, and returns what the kernel reports; send selects
// the send side, else the receive side.
func grantedBuffer(raw syscall.RawConn, send bool, set func(int) error) (int, error) {
	opt := unix.SO_RCVBUF
	if send {
		opt = unix.SO_SNDBUF
	}
	size, err := bufferSize(raw, opt)
	if err != nil || size >= quicBufferWant {
		return size, err
	}
	// Errors are ignored: success is judged by reading the size back.
	_ = set(quicBufferWant)
	if size, err = bufferSize(raw, opt); err != nil || size >= quicBufferWant {
		return size, err
	}
	_ = forceBuffer(raw, send)
	return bufferSize(raw, opt)
}

func bufferSize(raw syscall.RawConn, opt int) (int, error) {
	var size int
	var serr error
	if err := raw.Control(func(fd uintptr) {
		size, serr = unix.GetsockoptInt(int(fd), unix.SOL_SOCKET, opt)
	}); err != nil {
		return 0, err
	}
	return size, serr
}

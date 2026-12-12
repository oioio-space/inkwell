//go:build !unix

package p2p

// probeUDPBuffers cannot measure here: quic-go keeps its own message.
func probeUDPBuffers() (recv, send int, ok bool) { return 0, 0, false }

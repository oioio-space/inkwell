//go:build !unix

package p2p

import "testing"

// TestUDPBufferProbe checks that the probe says it cannot measure, so quic-go keeps its own message.
func TestUDPBufferProbe(t *testing.T) {
	if _, _, ok := probeUDPBuffers(); ok {
		t.Error("probeUDPBuffers() ok on a platform without a probe")
	}
}

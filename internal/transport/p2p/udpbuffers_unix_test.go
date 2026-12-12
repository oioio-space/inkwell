//go:build unix

package p2p

import "testing"

// TestUDPBufferProbe checks that the real probe measures both sides here.
func TestUDPBufferProbe(t *testing.T) {
	recv, send, ok := probeUDPBuffers()
	if !ok || recv <= 0 || send <= 0 {
		t.Errorf("probeUDPBuffers() = %d, %d, %v; want positive sizes, true", recv, send, ok)
	}
}

package bridge_test

import (
	"testing"
	"testing/synctest"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/protocol"
)

// TestBR1HeldBytesPerSlowPeerAreBounded (BR1-1, BR1-2): whatever the webview pushes to a peer that
// reads nothing, the router holds at most RepoOutputBytesPerPeer of sync payload, plus one
// oversized message (at most one `net` envelope) and the presence bound, and exactly what was
// admitted. Bytes are read from the router's own count, never from time.
func TestBR1HeldBytesPerSlowPeerAreBounded(t *testing.T) {
	const (
		big      = protocol.RepoOutputBytesPerPeer + protocol.RepoOutputBytesPerPeer/4
		overhead = 64 // charged to the sync bound per message (spec §16.3 OB-4)
		presence = protocol.EphemeralBurst * protocol.MaxEphemeralBytes
	)
	// synced is the payload admitted of a flood of messages of size bytes.
	synced := func(size int) int { return protocol.RepoOutputBytesPerPeer / (size + overhead) * size }
	type flood struct {
		kind    bridge.Kind
		size, n int
	}
	cases := []struct {
		name   string
		floods []flood // in order
		want   int
	}{
		{name: "sync flood", floods: []flood{{bridge.Message, 1 << 20, 64}}, want: synced(1 << 20)},
		{name: "small sync flood", floods: []flood{{bridge.Message, 4 << 10, 8192}}, want: synced(4 << 10)},
		{name: "oversized flood", floods: []flood{{bridge.Message, big, 8}}, want: big},
		{name: "presence flood", floods: []flood{{bridge.Presence, 4 << 10, 1024}}, want: presence},
		{
			// The sync flood comes last: its overflow makes the router drop presence too.
			name: "three classes",
			floods: []flood{
				{bridge.Message, big, 1}, {bridge.Presence, 4 << 10, 1024}, {bridge.Message, 1 << 20, 64},
			},
			want: big + presence + synced(1<<20),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g := newRig(t, "slow")
				g.node.holdPeer("slow")
				seq := 0
				for _, f := range tc.floods {
					for range f.n {
						g.push(f.kind, "slow", seq, f.size)
						seq++
						synctest.Wait()
						if got := linkTo(t, g.r, "slow").PendingBytes; got > tc.want {
							t.Fatalf("after %d pushes the router holds %d bytes, want at most %d", seq, got, tc.want)
						}
					}
				}
				if got := linkTo(t, g.r, "slow").PendingBytes; got != tc.want {
					t.Errorf("the router holds %d bytes, want %d", got, tc.want)
				}
			})
		})
	}
}

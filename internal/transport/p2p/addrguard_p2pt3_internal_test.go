// P2PT3 freeze guard: the tests of this file are the block's executable specification, red on main until the fix
// (addrGuard.pin does not exist there); the gate runs them with -tags p2pt3pin, apart from P2PT3-1 (-tags p2pt3spec),
// which builds on main. The implementation commit removes this comment and the build line below so that every suite
// runs them (gate criterion « structure »).

//go:build p2pt3pin

package p2p

import (
	"slices"
	"testing"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	ma "github.com/multiformats/go-multiaddr"
)

// addrsAre fails the test unless g's Addrs(id) holds exactly want, in any order.
func addrsAre(t *testing.T, g *addrGuard, id peer.ID, step string, want ...ma.Multiaddr) {
	t.Helper()
	got := g.Addrs(id)
	if len(got) != len(want) || slices.ContainsFunc(want, func(w ma.Multiaddr) bool { return !slices.ContainsFunc(got, w.Equal) }) {
		t.Fatalf("%s: Addrs = %v, want %v", step, got, want)
	}
}

// TestP2PT3_2GuardPinLivesForItsCall proves P2PT3-2 (plan
// docs/plans/2026-12-21-p2pt3-connect-addresses-survive-identify.md): the addresses a dial of the node pins are in
// the peerstore's Addrs from pin to unpin, whatever identify sweeps meanwhile, and the pin itself ends with its call;
// each call's pin is its own (two calls to one peer, one ends, the other's addresses stay); a pinned address is read
// as the peerstore stores it (without the /p2p/<id> suffix, never under another peer's id), so an address both pinned
// and stored is read once and outlives the pin as the peerstore's own.
func TestP2PT3_2GuardPinLivesForItsCall(t *testing.T) {
	g, err := newAddrGuard(nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = g.Close() })
	p, other := newKeyedPeer(t), newKeyedPeer(t)
	x := ma.StringCast("/ip4/1.2.3.4/udp/4001/quic-v1")
	y := ma.StringCast("/ip4/5.6.7.8/udp/4001/quic-v1")
	has := func(step string, want ...ma.Multiaddr) { t.Helper(); addrsAre(t, g, p.id, step+" (P2PT3-2)", want...) }

	unpinX := g.pin(p.id, []ma.Multiaddr{x})
	unpinY := g.pin(p.id, []ma.Multiaddr{y})
	g.AddAddrs(p.id, []ma.Multiaddr{x, y}, peerstore.TempAddrTTL) // the host's Connect
	g.UpdateAddrs(p.id, peerstore.TempAddrTTL, 0)                 // identify's last-disconnect sweep
	has("two calls in flight, after identify's sweep", x, y)
	unpinX()
	has("the first call ended", y)
	unpinY()
	has("both calls ended")

	g.AddAddrs(p.id, []ma.Multiaddr{x}, peerstore.RecentlyConnectedAddrTTL+1)                  // stored by someone else
	unpin := g.pin(p.id, []ma.Multiaddr{x.Encapsulate(ma.StringCast("/p2p/" + p.id.String())), // the caller's form
		y.Encapsulate(ma.StringCast("/p2p/" + other.id.String()))}) // another peer's address: never this peer's
	has("a pinned address the peerstore also stores, and another peer's", x)
	unpin()
	has("the pin ended, the stored address stays", x)
}

// identifyLastDisconnect is identify's last-disconnect handler for id after its Connectedness check, the calls of
// go-libp2p p2p/protocol/identify/id.go:1058-1072 (pinned fork) in their order, on the node's peerstore.
func identifyLastDisconnect(g *addrGuard, id peer.ID) {
	addrs := g.Addrs(id) // 1059
	g.UpdateAddrs(id, peerstore.ConnectedAddrTTL, peerstore.TempAddrTTL)
	g.AddAddrs(id, addrs, peerstore.RecentlyConnectedAddrTTL)
	g.UpdateAddrs(id, peerstore.TempAddrTTL, 0)
}

// TestP2PT3_2IdentifyRecordsAPinAsTheHostWrite proves the other half of P2PT3-2: identify's last-disconnect read
// (id.go:1059), the one reader that writes back what it reads, treats a dial's pinned address exactly as it treats the
// host's own TempAddrTTL write of that address today. For a peer the node wants it records it with
// RecentlyConnectedAddrTTL, which outlives the call as identify's record, not as a pin; for a stranger the guard drops
// that record (P2PT2-3) and nothing outlives the call. Each end state is compared with today's, where the host's write
// is the only copy of the caller's address.
func TestP2PT3_2IdentifyRecordsAPinAsTheHostWrite(t *testing.T) {
	x := ma.StringCast("/ip4/1.2.3.4/udp/4001/quic-v1")
	for _, wanted := range []bool{true, false} {
		after := func(pinned bool) []ma.Multiaddr {
			g, err := newAddrGuard(nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = g.Close() }()
			p := newKeyedPeer(t)
			g.setWanted(p.id, wanted)
			unpin := func() {}
			if pinned {
				unpin = g.pin(p.id, []ma.Multiaddr{x})
			}
			g.AddAddrs(p.id, []ma.Multiaddr{x}, peerstore.TempAddrTTL) // the host's Connect
			identifyLastDisconnect(g, p.id)
			unpin()
			got := g.Addrs(p.id)
			g.UpdateAddrs(p.id, peerstore.RecentlyConnectedAddrTTL, 0) // what is left is identify's record, or nothing
			if rest := g.Addrs(p.id); len(rest) != 0 {
				t.Errorf("wanted %t, pinned %t: %v left that is not identify's RecentlyConnectedAddrTTL record", wanted, pinned, rest)
			}
			return got
		}
		today, pinned := after(false), after(true)
		if len(today) != len(pinned) || !slices.EqualFunc(today, pinned, ma.Multiaddr.Equal) {
			t.Errorf("wanted %t: after identify's last-disconnect handler and the call's end the peerstore holds %v with "+
				"the pin, %v with the host's write alone; want the same (P2PT3-2)", wanted, pinned, today)
		}
		if want := map[bool]int{true: 1, false: 0}[wanted]; len(pinned) != want {
			t.Errorf("wanted %t: %v outlives the call, want %d address (P2PT2-3)", wanted, pinned, want)
		}
	}
}

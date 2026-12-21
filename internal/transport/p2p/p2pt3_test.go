// P2PT3 freeze guard: the tests of this file are the block's executable specification, red on main until the fix;
// the gate runs them with -tags p2pt3spec, and the implementation commit removes this comment and the build line below
// so that every suite runs them (gate criterion « structure »). The default suite and lint stay green meanwhile (plan,
// § 7 « Gate and freeze »).

//go:build p2pt3spec

package p2p_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	ma "github.com/multiformats/go-multiaddr"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
)

// sweepPeerstore wraps a node's peerstore (p2p.SetWrapPeerstore), above the guard, to put identify's last sweep of a
// disconnected peer's temporary addresses where a real scheduler may put it, every time: between the host's Connect
// writing the caller's addresses (basic_host.go:547, TempAddrTTL, without identify's addrMu) and the swarm reading
// them for the dial (swarm_dial.go:294, addrsForDial). identify's last-disconnect handler (id.go:1039-1072, pinned
// fork) reads the peer's addresses (1059), re-times its ConnectedAddrTTL ones to TempAddrTTL (1070), re-adds what it
// read with RecentlyConnectedAddrTTL (1071; the node's guard drops that write for a peer it does not want, rule
// P2PT2-3), then deletes every TempAddrTTL address (1072): the caller's included, since the peerstore keeps one entry per address
// and AddAddrs never lowers a TTL. Nothing orders that handler against the node's next Connect: ClosePeer returns
// before it runs (swarm_conn.go doClose), and the swarm reports NotConnected from the moment the connection is gone.
type sweepPeerstore struct {
	peerstore.Peerstore
	peerstore.CertifiedAddrBook
	target atomic.Pointer[peer.ID]
	armed  atomic.Bool // the next UpdateAddrs(target, TempAddrTTL, 0) is held
	// held is true from the sweep's arrival (sweepAt) to its end (swept); a TempAddrTTL write of target meanwhile
	// closes added, after which every read of target's addresses waits for swept and sets heldRead.
	held, heldRead               atomic.Bool
	sweepAt, swept, added, freed chan struct{}
	release, markAdded           func()
}

func newSweepPeerstore(o *p2p.Options) *sweepPeerstore {
	h := &sweepPeerstore{
		sweepAt: make(chan struct{}), swept: make(chan struct{}), added: make(chan struct{}),
		freed: make(chan struct{}),
	}
	h.release = sync.OnceFunc(func() { close(h.freed) })
	h.markAdded = sync.OnceFunc(func() { close(h.added) })
	p2p.SetWrapPeerstore(o, func(ps peerstore.Peerstore) peerstore.Peerstore {
		h.Peerstore, h.CertifiedAddrBook = ps, ps.(peerstore.CertifiedAddrBook)
		return h
	})
	return h
}

func (h *sweepPeerstore) is(p peer.ID) bool {
	id := h.target.Load()
	return id != nil && *id == p
}

func (h *sweepPeerstore) UpdateAddrs(p peer.ID, oldTTL, newTTL time.Duration) {
	if !h.is(p) || oldTTL != peerstore.TempAddrTTL || newTTL != 0 || !h.armed.CompareAndSwap(true, false) {
		h.Peerstore.UpdateAddrs(p, oldTTL, newTTL)
		return
	}
	h.held.Store(true)
	close(h.sweepAt)
	<-h.freed
	h.Peerstore.UpdateAddrs(p, oldTTL, newTTL)
	h.held.Store(false)
	close(h.swept)
}

func (h *sweepPeerstore) AddAddrs(p peer.ID, addrs []ma.Multiaddr, ttl time.Duration) {
	h.Peerstore.AddAddrs(p, addrs, ttl)
	if h.is(p) && ttl == peerstore.TempAddrTTL && h.held.Load() {
		h.markAdded()
	}
}

func (h *sweepPeerstore) Addrs(p peer.ID) []ma.Multiaddr {
	if h.is(p) {
		select {
		case <-h.added:
			h.heldRead.Store(true)
			<-h.swept
		default:
		}
	}
	return h.Peerstore.Addrs(p)
}

// reconnectThroughSweep is P2PT3-1 for one kind of link: from connects to target at addrs, closeLink ends that link,
// and while identify's last-disconnect sweep of target's temporary addresses is held, from connects again at addrs; the
// sweep runs between the host's write of addrs and the swarm's read of them. On main the sweep deletes them and the
// second Connect fails with « no addresses ».
func reconnectThroughSweep(t *testing.T, ps *sweepPeerstore, from *simNode, target transport.PeerID, addrs []string,
	closeLink func(),
) {
	t.Helper()
	id, _ := p2p.LibP2PID(target)
	ps.target.Store(&id)
	if err := from.Connect(t.Context(), target, addrs); err != nil {
		t.Fatalf("Connect 1: %v", err)
	}
	expectEventWithin(t, from, transport.PeerUp, target, wait)
	synctest.Wait()

	ps.armed.Store(true)
	closeLink()
	awaitClosed(t, ps.sweepAt, "identify's last-disconnect sweep of temporary addresses")
	expectEventWithin(t, from, transport.PeerDown, target, wait)
	res := make(chan error, 1)
	go func() { res <- from.Connect(t.Context(), target, addrs) }()
	awaitClosed(t, ps.added, "the second Connect's write of the caller's addresses")
	ps.release()
	awaitClosed(t, ps.swept, "identify's sweep, released")
	err := <-res
	if !ps.heldRead.Load() {
		t.Fatalf("the second Connect (%v) read no address while identify's sweep was held: the test's ordering is stale", err)
	}
	if err != nil {
		t.Fatalf("Connect 2, identify's sweep between the host's address write and the swarm's read: %v; "+
			"want a link to the caller's addresses (P2PT3-1)", err)
	}
	expectEventWithin(t, from, transport.PeerUp, target, wait)
}

// TestP2PT3_1ConnectAfterDisconnectDialsItsAddresses proves P2PT3-1 (plan
// docs/plans/2026-12-21-p2pt3-connect-addresses-survive-identify.md) for a direct link (reconnectThroughSweep): a
// Connect made right after the last connection to a peer the node does not want closed dials the addresses its caller
// gave. On main it fails with « no addresses », the failure TestResumedLinkKeepsHybrid shows intermittently since
// P2PT2.
func TestP2PT3_1ConnectAfterDisconnectDialsItsAddresses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		var o p2p.Options
		ps := newSweepPeerstore(&o)
		defer ps.release() // no handler stays parked when the test stops early
		a := nn.nodeAt(t, 1, false, o)
		stranger := nn.nodeAt(t, 3, true, p2p.Options{})
		id, _ := p2p.LibP2PID(stranger.Local())
		reconnectThroughSweep(t, ps, a, stranger.Local(), stranger.Addrs(), func() {
			if err := a.Host().Network().ClosePeer(id); err != nil {
				t.Errorf("ClosePeer: %v", err)
			}
		})
	})
}

// TestP2PT3_1ReconnectThroughRelayDialsItsAddresses proves P2PT3-1 for a circuit (reconnectThroughSweep): b, which
// does not want a, connects to a through the relay, its circuits close, and it connects through the relay again. The
// circuit addresses are stored under a's id, so the guard's relay exemption (P2PT2-3) does not keep them. On main it
// fails with « no addresses », the failure TestUpgradeLateLinkClosed/kept_renewed_circuit shows under load (plan
// § 1.1).
func TestP2PT3_1ReconnectThroughRelayDialsItsAddresses(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(2)
		nn.blockDirect(true) // the circuit is the only link: no direct upgrade keeps b connected to a
		relays := nn.relay(t, p2p.RelayOptions{})
		o := p2p.Options{Relays: relays}
		ps := newSweepPeerstore(&o)
		defer ps.release()
		a := nn.node(t, 1, p2p.Options{Relays: relays})
		b := nn.node(t, 2, o)
		waitRelayAddr(t, a)
		reconnectThroughSweep(t, ps, b, a.Local(), relayAddrs(a), func() { closeCircuits(b, a.Local()) })
	})
}

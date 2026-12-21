package p2p

import (
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/core/peerstore"
	"github.com/libp2p/go-libp2p/core/record"
	"github.com/libp2p/go-libp2p/p2p/host/peerstore/pstoremem"
	ma "github.com/multiformats/go-multiaddr"
)

// addrGuard is the node's peerstore (rules P2PT2-1..3, docs/plans/2026-12-21-p2pt2-forget-on-last-disconnect.md):
// libp2p remembers after the last disconnect only the peers the node wants and its relays. identify
// writes a peer's addresses with RecentlyConnectedAddrTTL once it is no longer connected, in two places
// nothing orders against the node (its last-disconnect handler, identify/id.go:1059-1071, and a
// response consumed after the close, id.go:782-814). The peerstore carries no provenance, so the guard
// drops every write that can insert an address (AddAddr, AddAddrs, SetAddr, SetAddrs,
// ConsumePeerRecord) with that TTL for a peer the node does not want, that is not a relay and not
// connected, whoever calls it (identify is the only caller in the build); the decision and the write
// are one critical section with ClearAddrs, so the cleanup of Hangup and Drop is never undone. The
// other address methods cannot insert one (UpdateAddrs only re-times stored addresses, RemovePeer
// keeps them, the rest read) and pass through untouched, as does every call of another kind.
//
// A response identify sampled while the peer was Connected (id.go:783) and writes after the clear
// carries ConnectedAddrTTL and passes; identify's own last-disconnect handler for that connection
// waits for the same addrMu, then re-times it to TempAddrTTL (1070) and expires it (1072), with its
// re-add dropped here (1071): that case rests on identify's addrMu, not on mu.
//
// Lock order: Node.mu → mu (Want, unwant, the clear before a dial) and identify's addrMu → mu
// (AddAddrs). Under mu the guard calls only the swarm's Connectedness (its conns read lock, then a
// connection's streams lock) and the inner peerstore (its address book lock, then its subscription
// lock); none of those is held by code that calls back into the guard, and none calls into the node.
//
// Addrs also returns the addresses of the node's dials in flight (pin, rules P2PT3-1, -2,
// docs/plans/2026-12-21-p2pt3-connect-addresses-survive-identify.md); pins are not writes, so the
// policy above does not apply to them. pinMu is a leaf: nothing is called under it.
type addrGuard struct {
	peerstore.Peerstore
	peerstore.CertifiedAddrBook
	relays map[peer.ID]peer.AddrInfo
	net    atomic.Pointer[network.Network] // set once the host exists; nil: not connected
	// mu orders a guarded write, from its decision to the write itself, with ClearAddrs.
	mu     sync.Mutex
	wanted map[peer.ID]struct{} // the keys of Node.want, under mu
	// pinMu, a leaf lock, guards pins: the addresses of the node's dials in flight, per peer (P2PT3-1, -2).
	pinMu sync.Mutex
	pins  map[peer.ID][]*[]ma.Multiaddr
}

func newAddrGuard(relays map[peer.ID]peer.AddrInfo) (*addrGuard, error) {
	ps, err := pstoremem.NewPeerstore()
	if err != nil {
		return nil, err
	}
	return &addrGuard{Peerstore: ps, CertifiedAddrBook: ps, relays: relays, wanted: make(map[peer.ID]struct{}), pins: make(map[peer.ID][]*[]ma.Multiaddr)}, nil
}

// setWanted records that the node wants id, or no longer does.
func (g *addrGuard) setWanted(id peer.ID, wanted bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if wanted {
		g.wanted[id] = struct{}{}
	} else {
		delete(g.wanted, id)
	}
}

// keepsLocked reports whether a RecentlyConnectedAddrTTL write of id's addresses is kept: id is
// wanted or connected (Connected or Limited). g.mu is held.
func (g *addrGuard) keepsLocked(id peer.ID) bool {
	if _, wanted := g.wanted[id]; wanted {
		return true
	}
	if nw := g.net.Load(); nw != nil {
		switch (*nw).Connectedness(id) {
		case network.Connected, network.Limited:
			return true
		}
	}
	return false
}

// write runs w, a write of id's addresses with ttl, unless the guard drops it: a write with
// RecentlyConnectedAddrTTL for a peer that is not a relay is decided and made under mu.
func (g *addrGuard) write(id peer.ID, ttl time.Duration, w func()) {
	if _, relay := g.relays[id]; ttl != peerstore.RecentlyConnectedAddrTTL || relay {
		w()
		return
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.keepsLocked(id) {
		w()
	}
}

func (g *addrGuard) AddAddr(id peer.ID, addr ma.Multiaddr, ttl time.Duration) {
	g.AddAddrs(id, []ma.Multiaddr{addr}, ttl) // as pstoremem's AddAddr does
}

func (g *addrGuard) AddAddrs(id peer.ID, addrs []ma.Multiaddr, ttl time.Duration) {
	g.write(id, ttl, func() { g.Peerstore.AddAddrs(id, addrs, ttl) })
}

func (g *addrGuard) SetAddr(id peer.ID, addr ma.Multiaddr, ttl time.Duration) {
	g.SetAddrs(id, []ma.Multiaddr{addr}, ttl) // as pstoremem's SetAddr does
}

// SetAddrs inserts an address it does not hold (pstoremem addr_book.go:524-574), so it is guarded as
// AddAddrs is.
func (g *addrGuard) SetAddrs(id peer.ID, addrs []ma.Multiaddr, ttl time.Duration) {
	g.write(id, ttl, func() { g.Peerstore.SetAddrs(id, addrs, ttl) })
}

// ConsumePeerRecord inserts the addresses of a signed record (pstoremem addr_book.go:331-388), so it
// is guarded as AddAddrs is, for the peer the record names; a dropped record is not accepted. An
// envelope that holds no peer record is the inner book's to reject.
func (g *addrGuard) ConsumePeerRecord(env *record.Envelope, ttl time.Duration) (accepted bool, err error) {
	r, err := env.Record()
	rec, ok := r.(*peer.PeerRecord)
	if err != nil || !ok {
		return g.CertifiedAddrBook.ConsumePeerRecord(env, ttl)
	}
	g.write(rec.PeerID, ttl, func() { accepted, err = g.CertifiedAddrBook.ConsumePeerRecord(env, ttl) })
	return accepted, err
}

// ClearAddrs clears id's addresses after any guarded write in progress, never between its decision
// and its write.
func (g *addrGuard) ClearAddrs(id peer.ID) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.Peerstore.ClearAddrs(id)
}

// pin makes Addrs(id) hold addrs until unpin is called (P2PT3-1, -2): the swarm reads the addresses
// it dials from the peerstore only (swarm_dial.go addrsForDial), and identify's last-disconnect
// handler may delete the TempAddrTTL entry the host's Connect wrote for them (id.go:1072).
func (g *addrGuard) pin(id peer.ID, addrs []ma.Multiaddr) (unpin func()) {
	own := make([]ma.Multiaddr, 0, len(addrs))
	for _, a := range addrs {
		// as pstoremem stores it (addr_book.go:473-482): without the /p2p/<id> suffix, never another peer's
		if t, pid := peer.SplitAddr(a); t != nil && (pid == "" || pid == id) {
			own = append(own, t)
		}
	}
	p := &own
	g.pinMu.Lock()
	g.pins[id] = append(g.pins[id], p)
	g.pinMu.Unlock()
	return func() {
		g.pinMu.Lock()
		defer g.pinMu.Unlock()
		if g.pins[id] = slices.DeleteFunc(g.pins[id], func(q *[]ma.Multiaddr) bool { return q == p }); len(g.pins[id]) == 0 {
			delete(g.pins, id)
		}
	}
}

// Addrs is the inner peerstore's addresses of id and those of the node's dials to id in flight.
func (g *addrGuard) Addrs(id peer.ID) []ma.Multiaddr {
	addrs := g.Peerstore.Addrs(id)
	g.pinMu.Lock()
	defer g.pinMu.Unlock()
	for _, p := range g.pins[id] {
		for _, a := range *p {
			if !slices.ContainsFunc(addrs, a.Equal) {
				addrs = append(addrs, a)
			}
		}
	}
	return addrs
}

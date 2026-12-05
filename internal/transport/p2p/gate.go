package p2p

import (
	"log/slog"

	"github.com/libp2p/go-libp2p/core/control"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/net/conngater"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/quic-go/quic-go"

	"github.com/oioio-space/inkwell/internal/transport"
)

// gate is the node's connection gater. A peer is let in once it is
// authenticated and Options.Admit accepts it; the configured relays are always
// let in, since the node needs them whoever else is admitted. In RelayOnly
// mode a peer other than a relay must come through a relay circuit, so the
// node never exchanges a packet with its address.
type gate struct {
	*conngater.BasicConnectionGater
	admit     func(peer.ID) bool
	relays    map[peer.ID]peer.AddrInfo
	relayOnly bool
	// wanted and punch, if punch is not nil, bound the non-relay dials to a peer reachable only through
	// a relay (HP1, rule H-12): the second choke point of hole punching. wanted is Node.member: a
	// stranger (a non-member, or a peer admitted only by the invitation window) is never wanted.
	wanted func(peer.ID) bool
	punch  *punchGate
	// refused, if not nil, is told of each connection InterceptUpgraded closes, with the reason.
	refused func(peer.ID, error)
}

func (g gate) isRelay(p peer.ID) bool {
	_, ok := g.relays[p]
	return ok
}

// InterceptAddrDial refuses, in RelayOnly mode, to dial a direct address of
// anyone but a relay. Otherwise a direct address of a peer reachable only
// through a relay is dialed only by a hole punch the punch gate admitted: for
// a wanted peer, an address of its current grant, within its budgets (spec
// §8.6); for any other, never, so a stranger has no automatic path to the
// node. A peer not connected, or already connected directly, is dialed as
// before: by the dial loop, or an invitation.
func (g gate) InterceptAddrDial(p peer.ID, a ma.Multiaddr) bool {
	switch {
	case g.isRelay(p) || isCircuit(a):
		return true
	case g.relayOnly:
		return false
	case g.punch == nil || !g.punch.relayedOnly(p):
		return true
	}
	if !g.wanted(p) {
		return false
	}
	return g.punch.admitDial(p, a)
}

// InterceptSecured decides on an authenticated connection.
func (g gate) InterceptSecured(_ network.Direction, p peer.ID, addrs network.ConnMultiaddrs) bool {
	if _, err := KeyFromID(transport.PeerID(p.String())); err != nil {
		return false
	}
	if g.isRelay(p) {
		return true
	}
	if g.relayOnly && !isCircuit(addrs.RemoteMultiaddr()) {
		return false
	}
	return g.admit(p)
}

// InterceptUpgraded closes, inbound or outbound, a QUIC connection whose keys did not come from the hybrid group
// X25519MLKEM768 (spec §1.4.3), and tells refused why. It runs on the node and on the relay. TCP links and relay
// circuits pass here: their stream security, pqSecurity, already refused them before they were upgraded (the
// upgraded connection does not expose its TLS state).
func (g gate) InterceptUpgraded(c network.Conn) (bool, control.DisconnectReason) {
	var qc *quic.Conn
	if !c.As(&qc) {
		return true, 0
	}
	if err := requireHybridKEX(qc.ConnectionState().TLS); err != nil {
		if g.refused != nil {
			g.refused(c.RemotePeer(), err)
		}
		return false, 0
	}
	return true, 0
}

// isCircuit reports whether a goes through a relay circuit.
func isCircuit(a ma.Multiaddr) bool {
	_, err := a.ValueForProtocol(ma.P_CIRCUIT)
	return err == nil
}

// logRefused returns the gater's refused hook: it logs the reason (never the peer) and tells observe, if not nil.
func logRefused(log *slog.Logger, observe func(peer.ID, error)) func(peer.ID, error) {
	return func(p peer.ID, err error) {
		log.Warn("p2p: link refused after its handshake", "reason", err)
		if observe != nil {
			observe(p, err)
		}
	}
}

package p2p

import (
	"context"
	"errors"
	"fmt"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/protocol"
	"github.com/multiformats/go-multistream"

	"github.com/oioio-space/inkwell/internal/transport"
)

// ProtocolLobbyV2 is the lobby of hybrid lists (spec §8.9): the request carries the ML-DSA-65 key of the device that
// joins, and the answer is written in pieces (the Welcome streamed op by op), under the deadlines its two ends set.
const ProtocolLobbyV2 = "/inkwell/lobby/2.0.0"

// ErrLobbyVersion is [transport.ErrLobbyVersion]: the peer answered `na` (multistream-select) to every version offered.
var ErrLobbyVersion = transport.ErrLobbyVersion

// LobbyV2Handler answers one request of /inkwell/lobby/2.0.0 from a peer that is connected but may not be a member.
// proven is the ML-DSA-65 key the peer proved on the stream's connection (spec §8.8.3): the only key the handler
// may take for it, never one read from req. w is the answer, written in pieces, each under the deadline the handler
// sets on it. The handler returns false to reset the stream, without an answer or in the middle of one; true ends the
// answer, and the stream closes once the peer has read it. ctx ends with the node, after three minutes, or when the stream ends: the stranger reset or closed it, or the connection went (rule IV-4).
type LobbyV2Handler func(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool

// HandleLobbyV2 sets the handler of lobby requests of version 2.0.0; nil removes it. The node serves the protocol only
// while a handler is set: without one, a peer that offers it is told it is not served (multistream-select's `na`). It
// may be called at any time.
func (n *Node) HandleLobbyV2(h LobbyV2Handler) {
	if h == nil {
		n.lobbyV2.Store(nil)
		n.h.RemoveStreamHandler(ProtocolLobbyV2)
		return
	}
	n.lobbyV2.Store(&h)
	n.h.SetStreamHandler(ProtocolLobbyV2, n.held(scopeLobby, n.handleLobbyV2Stream))
}

// handleLobbyV2Stream serves one lobby stream of version 2.0.0: one request frame, then the answer the handler writes.
func (n *Node) handleLobbyV2Stream(s network.Stream) {
	n.serveLobby(s, func() bool { return n.lobbyV2.Load() != nil }, func(ctx context.Context, from transport.PeerID, req []byte) bool {
		h, proven := n.lobbyV2.Load(), n.linkKey(s.Conn())
		if h == nil || proven == nil { // held behind the link proof: a served stream's connection is proven
			return false
		}
		return (*h)(ctx, from, proven, req, s)
	})
}

// lobbyProtocols maps the lobby versions, in order, to their protocol identifiers.
func lobbyProtocols(versions []transport.LobbyVersion) ([]protocol.ID, error) {
	ids := make([]protocol.ID, 0, len(versions))
	for _, v := range versions {
		switch v {
		case transport.LobbyV2:
			ids = append(ids, ProtocolLobbyV2)
		default:
			return nil, fmt.Errorf("p2p: lobby: unsupported version %d: %w", v, ErrLobbyVersion)
		}
	}
	return ids, nil
}

// CallLobby opens a lobby stream to the peer to, which must be connected, offering versions in this order to
// multistream-select (spec §8.9.7: 2.0.0 first when both), and runs exchange on the version the peer chose: it writes
// the request and reads the answer, under the deadlines it sets. A peer that serves none of versions gives
// [ErrLobbyVersion]. A gate ([transport.LobbyGate], nil for none) is asked with the key the connection proved before
// the stream is opened, and ends the call with its error. The stream is reset when ctx ends or exchange fails, and
// closed otherwise.
func (n *Node) CallLobby(ctx context.Context, to transport.PeerID, versions []transport.LobbyVersion, gate transport.LobbyGate, exchange func(transport.LobbyVersion, transport.LobbyStream) error) error {
	id, ok := parseID(to)
	if !ok {
		return fmt.Errorf("p2p: lobby: %q is not a peer id", to)
	}
	ids, err := lobbyProtocols(versions)
	if err != nil {
		return err
	}
	if len(ids) == 0 {
		return fmt.Errorf("p2p: lobby: no version offered: %w", ErrLobbyVersion)
	}
	if n.isClosed() {
		return transport.ErrClosed
	}
	sctx := network.WithAllowLimitedConn(ctx, "inkwell lobby")
	sctx = network.WithNoDial(sctx, "the peer is connected")
	defer n.exchanging(id)() // the request is sent until the answer is read (IV-6)
	conn := n.bestConn(id, false)
	if conn == nil {
		return fmt.Errorf("p2p: lobby: %s: %w", to, network.ErrNoConn)
	}
	if err := n.awaitScoped(sctx, conn, scopeLobby); err != nil {
		return fmt.Errorf("p2p: lobby: %s: %w", to, err)
	}
	key := n.linkKey(conn) // read once, on the connection the stream is opened on (spec §8.9.6, AV-1)
	if gate != nil {
		if err := gate(key); err != nil { // before the stream: its opening writes the negotiation's first bytes
			return fmt.Errorf("p2p: lobby: %s: %w", to, err)
		}
	}
	s, err := conn.NewStream(sctx)
	if err != nil {
		return fmt.Errorf("p2p: lobby: open stream to %s: %w", to, err)
	}
	stop := context.AfterFunc(ctx, func() { _ = s.Reset() })
	defer stop()
	chosen, err := multistream.SelectOneOf(ids, s)
	if err != nil {
		_ = s.Reset()
		if _, na := errors.AsType[multistream.ErrNotSupported[protocol.ID]](err); na {
			return fmt.Errorf("%w (%s offered %v)", ErrLobbyVersion, to, ids)
		}
		return fmt.Errorf("p2p: lobby: negotiate with %s: %w", to, ctxErr(ctx, err))
	}
	_ = s.SetProtocol(chosen)
	if err := exchange(transport.LobbyV2, s); err != nil {
		_ = s.Reset()
		return ctxErr(ctx, err)
	}
	_ = s.Close()
	return nil
}

// ctxErr is ctx's error once ctx ended (the stream was reset for it), err otherwise.
func ctxErr(ctx context.Context, err error) error {
	if cerr := ctx.Err(); cerr != nil {
		return fmt.Errorf("%w (%w)", cerr, err)
	}
	return err
}

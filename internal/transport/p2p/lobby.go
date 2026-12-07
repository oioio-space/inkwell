package p2p

import (
	"context"
	"fmt"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
)

// ProtocolLobby is the libp2p protocol of the lobby: one request and one
// response on a stream, which is how a person who is not a member yet is let
// in (see package invite).
const ProtocolLobby = "/inkwell/lobby/1.0.0"

const (
	// MaxLobbyRequest bounds a lobby request, in bytes.
	MaxLobbyRequest = 4 << 10
	// MaxLobbyResponse bounds a lobby response, in bytes. It is larger than a
	// request because the answer to a joiner carries the member list.
	MaxLobbyResponse = 256 << 10

	// lobbyReadTimeout bounds how long a request takes to arrive.
	lobbyReadTimeout = 10 * time.Second
	// lobbyHandleTimeout bounds the handler, which may wait for a person.
	lobbyHandleTimeout = 3 * time.Minute
	// maxLobbyStreams bounds the lobby streams of one peer.
	maxLobbyStreams = 2
)

// LobbyHandler answers one lobby request from a peer that is connected but may
// not be a member. It returns ok = false to give no answer at all: the stream
// is reset, which tells a stranger nothing. ctx ends with the node, after
// three minutes, or when the stream ends: the stranger reset or closed it, or
// the connection went (rule IV-4).
type LobbyHandler func(ctx context.Context, from transport.PeerID, req []byte) (resp []byte, ok bool)

// HandleLobby sets the handler of lobby requests of version 1.0.0; nil removes it. The node serves the protocol only
// while a handler is set: without one, a peer that offers it is told it is not served (multistream-select's `na`), as a
// host of hybrid lists that serves 2.0.0 only (spec §8.9.7). It may be called at any time.
func (n *Node) HandleLobby(h LobbyHandler) {
	if h == nil {
		n.lobby.Store(nil)
		n.h.RemoveStreamHandler(ProtocolLobby)
		return
	}
	n.lobby.Store(&h)
	n.h.SetStreamHandler(ProtocolLobby, n.held(n.handleLobbyStream))
}

// handleLobbyStream serves one lobby stream of version 1.0.0: one request frame, one answer frame.
func (n *Node) handleLobbyStream(s network.Stream) {
	n.serveLobby(s, func() bool { return n.lobby.Load() != nil }, func(ctx context.Context, from transport.PeerID, req []byte) bool {
		h := n.lobby.Load()
		if h == nil {
			return false
		}
		resp, ok := (*h)(ctx, from, req)
		if !ok || len(resp) > MaxLobbyResponse {
			return false
		}
		_ = s.SetWriteDeadline(time.Now().Add(writeTimeout))
		return frame.Write(s, resp) == nil
	})
}

// serveLobby serves one lobby stream from a peer the node admits, if has says a handler is set: it reads the request
// frame, then answer writes the answer; false resets the stream. Once the answer is written, the stream closes when the
// peer has read it and closed its side, or after writeTimeout.
func (n *Node) serveLobby(s network.Stream, has func() bool, answer func(ctx context.Context, from transport.PeerID, req []byte) bool) {
	n.mu.Lock()
	if n.closed {
		n.mu.Unlock()
		_ = s.Reset()
		return
	}
	n.wg.Add(1)
	n.mu.Unlock()
	defer n.wg.Done()

	p := s.Conn().RemotePeer()
	name, ok := peerName(p)
	if !ok || !has() || !n.admitted(p) {
		_ = s.Reset()
		return
	}
	_ = s.SetReadDeadline(time.Now().Add(lobbyReadTimeout))
	req, err := frame.Read(s, MaxLobbyRequest)
	if err != nil {
		_ = s.Reset()
		return
	}
	_ = s.SetReadDeadline(time.Time{})
	defer n.exchanging(p)() // the request is read: the exchange is in progress until the reply is delivered (IV-6)
	ctx, cancel := context.WithTimeout(n.ctx, lobbyHandleTimeout)
	defer cancel()
	// The request is the stream's only frame: the read half's end (EOF, reset, the connection gone) is the
	// stream's, and it ends the handler's context (IV-4). It also tells, once the reply is written, that the
	// stranger read it and closed its side.
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		var b [1]byte
		_, _ = s.Read(b[:])
		cancel() // the stream ended: so does the request
	}()
	if !answer(ctx, name, req) {
		_ = s.Reset()
		<-ended
		return
	}
	_ = s.CloseWrite()
	linger := time.NewTimer(writeTimeout)
	defer linger.Stop()
	select {
	case <-ended: // the stranger read the reply and closed its side
		_ = s.Close()
	case <-linger.C:
		_ = s.Reset()
		<-ended
	}
}

// exchanging marks a lobby exchange with p in progress (rule IV-6): the end of a stranger window spares p's
// connections meanwhile. It returns the exchange's end, which closes them if p is no longer admitted then.
func (n *Node) exchanging(p peer.ID) (end func()) {
	n.mu.Lock()
	n.lobbying[p]++
	n.mu.Unlock()
	return func() {
		n.mu.Lock()
		n.lobbying[p]--
		idle := n.lobbying[p] == 0
		if idle {
			delete(n.lobbying, p)
		}
		closed := n.closed
		n.mu.Unlock()
		if idle && !closed {
			n.closeStranger(p)
		}
	}
}

// closeStranger closes the connections of p if it is no longer admitted, is not a relay and has no lobby exchange
// in progress (rule IV-6): the one rule of [Node.sweep] and of the end of an exchange.
func (n *Node) closeStranger(p peer.ID) {
	if _, relay := n.relays[p]; !relay && !n.inLobby(p) && !n.admitted(p) {
		_ = n.h.Network().ClosePeer(p)
	}
}

// inLobby reports whether a lobby exchange with p is in progress.
func (n *Node) inLobby(p peer.ID) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.lobbying[p] > 0
}

// AskLobby sends req to the lobby of peer to, which must be connected (see
// [Node.Connect]), and returns its response. Canceling ctx abandons the
// request. It fails if the peer does not answer: it has no lobby handler, or
// its handler gave no answer.
func (n *Node) AskLobby(ctx context.Context, to transport.PeerID, req []byte) ([]byte, error) {
	id, ok := parseID(to)
	if !ok {
		return nil, fmt.Errorf("p2p: lobby: %q is not a peer id", to)
	}
	if len(req) > MaxLobbyRequest {
		return nil, transport.ErrFrameTooLarge
	}
	if n.isClosed() {
		return nil, transport.ErrClosed
	}
	sctx := network.WithAllowLimitedConn(ctx, "inkwell lobby")
	sctx = network.WithNoDial(sctx, "the peer is connected")
	defer n.exchanging(id)() // the request is sent until the reply is read (IV-6)
	s, err := n.openProven(sctx, id, ProtocolLobby, false, nil)
	if err != nil {
		return nil, fmt.Errorf("p2p: lobby: open stream to %s: %w", to, err)
	}
	return exchangeLobby(ctx, s, to, req)
}

func exchangeLobby(ctx context.Context, s network.MuxedStream, to transport.PeerID, req []byte) ([]byte, error) {
	stop := context.AfterFunc(ctx, func() { _ = s.Reset() })
	defer stop()
	answered := false
	defer func() {
		if answered {
			_ = s.Close()
		} else {
			_ = s.Reset()
		}
	}()
	if err := frame.Write(s, req); err != nil {
		return nil, fmt.Errorf("p2p: lobby: %w", err)
	}
	// The request is length-framed. The host can close its read half as soon as
	// it replies, canceling our QUIC write half while the reply is still readable.
	resp, err := frame.Read(s, MaxLobbyResponse)
	if err != nil {
		if cerr := ctx.Err(); cerr != nil {
			return nil, cerr
		}
		return nil, fmt.Errorf("p2p: lobby: no answer from %s: %w", to, err)
	}
	answered = true
	return resp, nil
}

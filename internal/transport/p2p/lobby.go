package p2p

import (
	"context"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
)

const (
	// MaxLobbyRequest bounds a lobby request, in bytes.
	MaxLobbyRequest = 4 << 10

	// lobbyReadTimeout bounds how long a request takes to arrive.
	lobbyReadTimeout = 10 * time.Second
	// lobbyHandleTimeout bounds the handler, which may wait for a person.
	lobbyHandleTimeout = 3 * time.Minute
	// maxLobbyStreams bounds the lobby streams of one peer.
	maxLobbyStreams = 2
)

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
	if hook := n.opts.afterRead; hook != nil {
		hook(s.Conn())
	}
	if n.scopeGate(s.Conn(), scopeLobby) != nil { // the request is read: it is delivered only under the expectation of this moment (R-E3)
		_ = s.Reset()
		return
	}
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

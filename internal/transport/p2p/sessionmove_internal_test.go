package p2p

import (
	"testing"
	"time"

	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"
	ma "github.com/multiformats/go-multiaddr"
)

// peerConn is a lifecycleConn to a named peer.
type peerConn struct {
	*lifecycleConn
	to peer.ID
}

func (c peerConn) RemotePeer() peer.ID { return c.to }

// H-21 (NI5): a new direct connection starts the move schedule over (its next abandon waits 1 s again), a new circuit
// does not. Tested on the node's own handler: in a whole simulation the one-shot triggers (the arrival itself, the
// H-13 nudge) start moves of their own and hide the schedule.
func TestMoveResetOnNewDirect(t *testing.T) {
	const p = peer.ID("peer")
	for _, tc := range []struct {
		name  string
		addr  string
		reset bool
	}{
		{"direct", "/ip4/2.2.2.1/udp/8000/quic-v1", true},
		{"circuit", "/ip4/1.2.0.1/udp/8000/quic-v1/p2p/12D3KooWPjceQrSwdWXPyLLeABRXmuqt69Rg3sBYbU1Nft9HyQ6X/p2p-circuit", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			timer := time.AfterFunc(time.Hour, func() {})
			t.Cleanup(func() { timer.Stop() })
			ps := &peerState{id: p, moveFails: 5, moveTimer: timer}
			n := &Node{
				ctx: t.Context(), proofs: newProofSet(), chg: make(chan struct{}), log: discard,
				h: lifecycleHost{nw: &lifecycleNetwork{}}, peers: map[peer.ID]*peerState{p: ps},
			}
			n.onConn(peerConn{&lifecycleConn{addr: ma.StringCast(tc.addr)}, p})
			n.mu.Lock()
			fails, armed := ps.moveFails, ps.moveTimer
			n.mu.Unlock()
			if tc.reset && (fails != 0 || armed != nil) {
				t.Fatalf("H-21: after a new direct connection moveFails=%d timer=%v, want 0 and none", fails, armed != nil)
			}
			if !tc.reset && fails != 5 {
				t.Fatalf("H-21: a new circuit changed moveFails to %d, want 5", fails)
			}
		})
	}
}

// H-21 (NI5): every abandoned move arms the next one, the move to the direct connection and the H-15 move to the
// circuit kept alike (one in flight when the direct connection arrives keeps that arrival from starting its own move);
// a closed node or a forgotten peer arms nothing. Tested on moveOut itself: in a whole simulation, two circuits (the
// only case with an H-15 move) do not form on every seed.
func TestMoveRetryAfterAbandon(t *testing.T) {
	const p = peer.ID("peer")
	yes := func() bool { return true }
	circuit := &lifecycleConn{addr: ma.StringCast("/ip4/1.2.0.1/udp/8000/quic-v1/p2p/12D3KooWPjceQrSwdWXPyLLeABRXmuqt69Rg3sBYbU1Nft9HyQ6X/p2p-circuit")}
	for _, tc := range []struct {
		name      string
		c         network.Conn // nil: the move to the direct connection
		connected bool
		closed    bool
		armed     bool
	}{
		{"direct", nil, true, false, true},
		{"circuit", circuit, true, false, true},
		{"forgotten", nil, false, false, false},
		{"closed", nil, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ps := &peerState{id: p, connected: tc.connected, upgrading: true}
			n := &Node{
				ctx: t.Context(), log: discard, closed: tc.closed, peers: map[peer.ID]*peerState{p: ps},
				opts: Options{failUpgrade: yes, failCircuitMove: yes},
			}
			n.moveOut(ps, nil, tc.c)
			n.mu.Lock()
			fails, timer, upgrading := ps.moveFails, ps.moveTimer, ps.upgrading
			n.resetMoveLocked(ps)
			n.mu.Unlock()
			if upgrading {
				t.Fatal("the abandoned move left upgrading set")
			}
			if tc.armed && (fails != 1 || timer == nil) {
				t.Fatalf("H-21: after an abandoned move moveFails=%d timer=%v, want 1 and armed", fails, timer != nil)
			}
			if !tc.armed && (fails != 0 || timer != nil) {
				t.Fatalf("H-21: moveFails=%d timer=%v, want nothing armed", fails, timer != nil)
			}
		})
	}
}

// H-21 (NI5): a forgotten peer arms nothing more: settleLocked, which forgets a peer with no stream and no connection,
// resets its schedule and stops its timer.
func TestMoveResetOnForget(t *testing.T) {
	const p = peer.ID("peer")
	timer := time.AfterFunc(time.Hour, func() {})
	t.Cleanup(func() { timer.Stop() })
	ps := &peerState{id: p, moveFails: 4, moveTimer: timer}
	n := &Node{ctx: t.Context(), log: discard, chg: make(chan struct{}), peers: map[peer.ID]*peerState{p: ps}}
	n.mu.Lock()
	n.settleLocked(ps)
	fails, armed, kept := ps.moveFails, ps.moveTimer, n.peers[p]
	n.mu.Unlock()
	if kept != nil {
		t.Fatal("precondition: settleLocked kept the peer")
	}
	if fails != 0 || armed != nil {
		t.Fatalf("H-21: a forgotten peer kept moveFails=%d timer=%v, want 0 and none", fails, armed != nil)
	}
}

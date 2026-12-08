package p2p

import (
	"bytes"
	"crypto/ed25519"
	"sync/atomic"
	"testing"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
	"github.com/oioio-space/inkwell/protocol/linkproof"
)

// ni2brConn is a connection of peer p that the rule of R-E3 can close.
type ni2brConn struct {
	network.Conn
	p      peer.ID
	closed atomic.Bool
}

func (c *ni2brConn) RemotePeer() peer.ID { return c.p }
func (c *ni2brConn) IsClosed() bool      { return c.closed.Load() }
func (c *ni2brConn) Close() error        { c.closed.Store(true); return nil }

// ni2brHost is a host that knows its own ID and the connections of its network.
type ni2brHost struct {
	selfHost
	net network.Network
}

func (h ni2brHost) Network() network.Network { return h.net }

var _ host.Host = ni2brHost{}

// TestNI2brRuleCloseDropRestarts is P-18 (spec §8.7.5) for the frames R-E3 drops: the expectation changes, the rule
// closes the connection whose proven key it refuses and drops the frames that connection queued; the peer keeps
// another connection, so the receiver restarts its own session with it (a peer with no connection left is a departure,
// and nothing is owed).
// nameFromSeed is the peer name of the Ed25519 identity whose seed is the byte seed repeated (the internal tests'
// counterpart of key and idOf, which the external test package holds).
func nameFromSeed(seed byte) transport.PeerID {
	pub, _ := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize)).Public().(ed25519.PublicKey)
	return IDFromKey(pub)
}

func TestNI2brRuleCloseDropRestarts(t *testing.T) {
	self, _ := parseID(nameFromSeed(1))
	other, _ := parseID(nameFromSeed(2))
	keyGone, keyKept := []byte("the key of the refused connection"), []byte("the key the member list binds")

	for _, tc := range []struct {
		name      string
		keepsConn bool // the peer holds a second connection the expectation admits
		owed      bool
		bulk      bool // the dropped frames were queued by the bulk lane, outside P-18: its requester repairs (§8.1)
	}{
		{"another_connection_lives", true, true, false},
		{"last_connection_closed", false, false, false},
		{"bulk_frames_only", true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gone, kept := &ni2brConn{p: other}, &ni2brConn{p: other}
			conns := []network.Conn{gone}
			if tc.keepsConn {
				conns = append(conns, kept)
			}
			ps := &peerState{id: other, name: nameFromSeed(2), connected: true, admitted: true, opening: true}
			n := &Node{
				h:      ni2brHost{selfHost{id: self}, &recordingNetwork{conns: conns}},
				log:    discard,
				peers:  map[peer.ID]*peerState{other: ps},
				paced:  map[peer.ID]*pace{},
				budget: frame.NewBudget(1 << 10),
			}
			markProven(n, conns...)
			n.lproofs[gone].key = keyGone
			if tc.keepsConn {
				n.lproofs[kept].key = keyKept
			}
			if !n.budget.TryAcquire(10) {
				t.Fatal("no budget")
			}
			item := queued{ev: transport.Event{Kind: transport.Message, Peer: nameFromSeed(2)}, cost: 10, conn: gone}
			queued := func() int { return len(n.queue) }
			if tc.bulk {
				n.bulk = &Bulk{budget: frame.NewBudget(1 << 10)}
				if !n.bulk.budget.TryAcquire(10) {
					t.Fatal("no bulk budget")
				}
				n.bulk.queue = append(n.bulk.queue, item)
				queued = func() int { return len(n.bulk.queue) }
			} else {
				n.queue = append(n.queue, item)
			}

			n.Expect(nameFromSeed(2), linkproof.Expect{Key: keyKept, Member: true})

			if !gone.IsClosed() || queued() != 0 {
				t.Fatalf("the rule left the refused connection open (%v) or its frames queued (%d)", !gone.IsClosed(), queued())
			}
			if ps.resyncOwed != tc.owed {
				t.Errorf("session restart owed after R-E3 dropped the peer's frames = %v, want %v (the peer keeps a connection: %v)", ps.resyncOwed, tc.owed, tc.keepsConn)
			}
		})
	}
}

// TestNI2brResyncOnStaleStreamStaysOwed: a restart claimed by Resync (or by a failed write, rule L) while the stream
// it meant to replace was lost meanwhile (the connection's loss emptied or replaced the peer's current stream) is
// still owed: lostOut finds the stream stale and must leave the restart to the next opening, as Resync does for a
// peer with no stream (rule OB-5), not drop it. Without that no PeerDown and no PeerUp would ever follow the loss.
func TestNI2brResyncOnStaleStreamStaysOwed(t *testing.T) {
	for _, tc := range []struct {
		name      string
		graceful  bool // the retirement of Resync; a failed write (rule L) resets instead
		resync    bool
		current   bool // the peer's current stream is another one, not none
		connected bool
		opening   bool
		owed      bool
	}{
		{"resync_stream_lost", true, true, false, true, false, true},
		{"resync_stream_replaced", true, true, true, true, false, true},
		{"failed_write_stream_lost", false, true, false, true, false, true},
		{"reopening_peer", true, true, false, false, true, true},
		{"gone_peer", true, true, false, false, false, false},
		{"no_restart_asked", false, false, false, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stale := &lifecycleStream{conn: &lifecycleConn{}, reset: func() {}}
			ps := &peerState{connected: tc.connected, opening: tc.opening, up: true, admitted: true}
			if tc.current {
				ps.out = &lifecycleStream{conn: &lifecycleConn{}, reset: func() {}}
			}
			n := &Node{ctx: t.Context(), proofs: newProofSet(), chg: make(chan struct{}), h: lifecycleHost{nw: &lifecycleNetwork{}}}

			n.lostOut(ps, stale, false, tc.resync, false, tc.graceful)

			if ps.resyncOwed != tc.owed {
				t.Errorf("restart owed after a stale stream = %v, want %v", ps.resyncOwed, tc.owed)
			}
		})
	}
}

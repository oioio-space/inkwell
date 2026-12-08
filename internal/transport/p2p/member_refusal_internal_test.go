package p2p

import (
	"context"
	"crypto/ed25519"
	"errors"
	"log/slog"
	"testing"
	"testing/synctest"
	"time"

	"github.com/libp2p/go-libp2p/core/connmgr"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
	"github.com/oioio-space/inkwell/protocol/linkproof"
	"github.com/oioio-space/inkwell/protocol/syncack"
)

// connMgrStub is the connection manager of a hand-built node: it protects and unprotects nothing.
type connMgrStub struct{ connmgr.ConnManager }

func (connMgrStub) Protect(_ peer.ID, _ string)        {}
func (connMgrStub) Unprotect(_ peer.ID, _ string) bool { return false }

type parkHost struct{ openRecordingHost }

func (parkHost) ConnManager() connmgr.ConnManager { return connMgrStub{} }

// TestParkedPeerAnnouncedDown (spec §8.7.4): a peer that was announced and whose reopened session is refused for
// membership has no acknowledged session left: PeerDown is announced, the connection is kept, no opening runs while the
// opening is parked, and a new connection to the peer (P-17) opens again.
func TestParkedPeerAnnouncedDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		refused := &network.StreamError{Remote: true, ErrorCode: network.StreamErrorCode(syncack.NotMemberCode)}
		opened := make(chan struct{}, 4)
		n, ps, conns := refusalNode(t, testPeerID(t), func(context.Context) (network.Stream, error) {
			opened <- struct{}{}
			return nil, refused
		}, 1)
		live := conns[0]
		markProven(n, live)
		ps.up, ps.out = true, &retiringStream{}

		n.outLost(ps, ps.out, false, false, false) // the session is lost, its reopening refused for membership
		synctest.Wait()
		n.mu.Lock()
		parked, up := ps.parked, ps.up
		var downs int
		for _, q := range n.queue {
			if q.ev.Kind == transport.PeerDown {
				downs++
			}
		}
		n.mu.Unlock()
		if !parked || up || downs != 1 {
			t.Errorf("after the refusal: parked %v, up %v, PeerDown announced %d times; want parked, down, once", parked, up, downs)
		}
		if live.IsClosed() {
			t.Error("the refusal for membership closed the connection")
		}
		time.Sleep(time.Minute)
		n.mu.Lock()
		n.startOpenLocked(ps, false, nil) // nothing but a re-arm event starts an opening while parked
		n.mu.Unlock()
		synctest.Wait()
		if len(opened) != 1 {
			t.Errorf("openings = %d, want only the refused one", len(opened))
		}
		n.onConn(live) // a connection arrives (P-17)
		synctest.Wait()
		if len(opened) != 2 {
			t.Errorf("openings after the arrival of a connection = %d, want 2", len(opened))
		}
	})
}

// TestRearmDuringInflightOpeningNotLost (spec §8.7.4): a wake-up that arrives while an opening waits for its answer
// cancels the parking its refusal would cause (the refusal may predate the wake-up). The opening is made again, once,
// and when that one is refused too the peer parks: no retry storm.
func TestRearmDuringInflightOpeningNotLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		refused := &network.StreamError{Remote: true, ErrorCode: network.StreamErrorCode(syncack.NotMemberCode)}
		opened := make(chan struct{}, 8)
		release := make(chan struct{})
		n, ps, conns := refusalNode(t, testPeerID(t), func(context.Context) (network.Stream, error) {
			opened <- struct{}{}
			if len(opened) == 1 {
				<-release // the first opening is still waiting for its answer
			}
			return nil, refused
		}, 1)
		live := conns[0]
		markProven(n, live)

		n.mu.Lock()
		n.startOpenLocked(ps, false, nil)
		n.mu.Unlock()
		synctest.Wait()
		n.rearmAfterAck(live) // the peer's stream was accepted while the opening waits: nothing is parked yet
		close(release)
		synctest.Wait()
		time.Sleep(10 * time.Minute)
		n.mu.Lock()
		parked, opening := ps.parked, ps.opening
		n.mu.Unlock()
		if len(opened) != 2 {
			t.Errorf("openings = %d, want the refused one and one more after the wake-up", len(opened))
		}
		if !parked || opening {
			t.Errorf("after the second refusal: parked %v, opening %v; want parked, idle", parked, opening)
		}
		if live.IsClosed() {
			t.Error("a refusal for membership closed the connection")
		}
	})
}

// idConn is a hand-built connection to a real peer identity.
type idConn struct {
	*closableConn
	id peer.ID
}

func (c idConn) RemotePeer() peer.ID { return c.id }

// idHost is a hand-built node's host: it has an identity and no connection manager work to do.
type idHost struct {
	parkHost
	id peer.ID
}

func (h idHost) ID() peer.ID { return h.id }

func testPeerID(t *testing.T) peer.ID {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	p, ok := parseID(IDFromKey(pub))
	if !ok {
		t.Fatal("no peer identity from a generated key")
	}
	return p
}

// refusalNode is a hand-built node with one peer ps and conns to it, each opening with open.
func refusalNode(t *testing.T, p peer.ID, open func(context.Context) (network.Stream, error), n int) (*Node, *peerState, []network.Conn) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	var conns []network.Conn
	for range n {
		conns = append(conns, idConn{&closableConn{open: open}, p})
	}
	node := &Node{
		ctx: ctx, proofs: newProofSet(), chg: make(chan struct{}), wake: make(chan struct{}, 1),
		stats: map[peer.ID]*peerLink{}, peers: map[peer.ID]*peerState{}, scoped: map[peer.ID]*scopeStat{}, budget: frame.NewBudget(1 << 10), log: slog.New(slog.DiscardHandler),
		h: idHost{parkHost{openRecordingHost{net: &recordingNetwork{conns: conns}}}, testPeerID(t)},
	}
	t.Cleanup(func() { stopNode(node, cancel) })
	ps := &peerState{id: p, name: transport.PeerID(p.String()), connected: true, admitted: true}
	node.peers[p] = ps
	return node, ps, conns
}

// TestRearmDuringLocalMemberRefusalNotLost (spec §8.7.4): the opener's own refusal for membership (the peer is not
// a member to it yet) does not forget a wake-up that came while the opening waited for the proof of its connection.
func TestRearmDuringLocalMemberRefusalNotLost(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := testPeerID(t)
		n, ps, conns := refusalNode(t, p, func(context.Context) (network.Stream, error) { return nil, errors.New("not reached") }, 1)
		n.opts.ExpectMembers = true // the record says the peer is no member
		st := &linkState{c: conns[0], done: make(chan struct{})}
		n.lpMu.Lock()
		n.lproofs = map[network.Conn]*linkState{conns[0]: st}
		n.lpMu.Unlock()

		n.mu.Lock()
		n.startOpenLocked(ps, false, nil) // waits for the proof of its connection
		n.mu.Unlock()
		synctest.Wait()
		n.mu.Lock()
		n.wakeLocked(ps, conns[0]) // the peer's expectation changed meanwhile
		n.mu.Unlock()
		n.settleProof(st, []byte("a proven key"), nil)
		synctest.Wait()
		if got := n.openings.Load(); got != 2 {
			t.Errorf("openings = %d, want the first and one after the wake-up", got)
		}
	})
}

// TestOfferOpeningsOneWakeUpPerEvent (R-E4): an expectation change is one wake-up, however many connections it keeps:
// with two, the refusal that ends the first opening parks, and makes no second opening.
func TestOfferOpeningsOneWakeUpPerEvent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := testPeerID(t)
		refused := &network.StreamError{Remote: true, ErrorCode: network.StreamErrorCode(syncack.NotMemberCode)}
		n, ps, conns := refusalNode(t, p, func(context.Context) (network.Stream, error) { return nil, refused }, 2)
		markProven(n, conns...)
		n.opts.ExpectMembers = false

		n.offerOpenings(p, conns)
		synctest.Wait()
		n.mu.Lock()
		parked := ps.parked
		n.mu.Unlock()
		if got := n.openings.Load(); got != 1 || !parked {
			t.Errorf("after one event on two connections: openings %d, parked %v; want 1, parked", got, parked)
		}
	})
}

// TestExpectDropsFramesInTheStep (R-E3): Recv cannot return a frame of a connection the change closes, in the window
// between the close and the drop of its queued frames: Recv waits for the step.
func TestExpectDropsFramesInTheStep(t *testing.T) {
	p := testPeerID(t)
	n, _, conns := refusalNode(t, p, nil, 1)
	markProven(n, conns...)
	n.opts.ExpectMembers = false
	n.queue = []queued{{ev: transport.Event{Kind: transport.Message, Peer: "stale"}, conn: conns[0]}}
	got := make(chan error, 1)
	n.opts.afterExpectStore = func() { // the middle of the step: the connection is not yet closed
		go func() {
			ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
			defer cancel()
			_, err := n.Recv(ctx)
			got <- err
		}()
		time.Sleep(100 * time.Millisecond)
	}
	other := testKey(t)
	n.Expect(transport.PeerID(p.String()), linkproof.Expect{Key: other}) // the proven key of the connection is not this one
	if err := <-got; err == nil {
		t.Error("Recv returned a frame of the connection the step closed")
	}
	if !conns[0].IsClosed() {
		t.Error("the change did not close the connection")
	}
}

func testKey(t *testing.T) []byte {
	t.Helper()
	return []byte("another key than the proven one")
}

package p2p

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"
	"github.com/libp2p/go-libp2p/core/peer"

	"github.com/oioio-space/inkwell/internal/transport"
)

// selfHost is a host that knows only its own ID.
type selfHost struct {
	host.Host
	id peer.ID
}

func (h selfHost) ID() peer.ID { return h.id }

// TestResyncWithNoStreamIsOwedToTheNextOpening (OB-5): a resync asked while the outbound stream is
// being replaced has no stream to close; it answers true (the opening that follows announces the
// peer down, then up) and marks the peer, and it answers false when nothing will open.
func TestResyncWithNoStreamIsOwedToTheNextOpening(t *testing.T) {
	name := func(seed byte) transport.PeerID {
		pub, _ := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{seed}, ed25519.SeedSize)).Public().(ed25519.PublicKey)
		return IDFromKey(pub)
	}
	self, _ := parseID(name(1))
	other, _ := parseID(name(2))
	gone, _ := parseID(name(3))
	opening := &peerState{id: other, connected: true, opening: true}
	idle := &peerState{id: gone}
	n := &Node{
		h:     selfHost{id: self},
		peers: map[peer.ID]*peerState{other: opening, gone: idle},
		paced: map[peer.ID]*pace{},
	}
	if !n.Resync(name(2)) || !opening.resyncOwed {
		t.Errorf("Resync(peer being reopened) = false or unmarked (%v), want true and resyncOwed", opening.resyncOwed)
	}
	if n.Resync(name(3)) || idle.resyncOwed {
		t.Error("Resync(peer with nothing opening) = true or marked, want false")
	}
}

// endStream records how a stream was ended.
type endStream struct {
	network.Stream
	closed, reset atomic.Bool
}

func (s *endStream) SetWriteDeadline(time.Time) error { return nil }
func (s *endStream) Close() error                     { s.closed.Store(true); return nil }
func (s *endStream) Reset() error                     { s.reset.Store(true); return nil }

// TestResyncDuringAMoveRetirementNeverResets (OB-5): a move to a direct connection keeps the old
// stream retiring for up to a minute; a resync in that window retires the current stream too, and
// when its watcher then finds it neither current nor the (single) retiring one it must not reset
// it: what was written to it would be discarded at the peer.
func TestResyncDuringAMoveRetirementNeverResets(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		live := &closableConn{open: func(ctx context.Context) (network.Stream, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		}}
		n := &Node{ctx: ctx, proofs: newProofSet(), chg: make(chan struct{}), h: openRecordingHost{
			net: &recordingNetwork{conns: []network.Conn{live}},
		}}
		markProven(n, live)
		defer func() {
			n.mu.Lock()
			n.closed = true
			n.mu.Unlock()
			cancel()
			n.wg.Wait()
		}()
		old, cur := &endStream{}, &endStream{}
		ps := &peerState{connected: true, admitted: true, out: cur}
		ps.retire(old) // a move just replaced old
		n.retireOut(ps, cur)
		// The watcher of cur wakes up with its read side closed.
		n.outLost(ps, cur, false, false, false)
		synctest.Wait()
		if cur.reset.Load() || !cur.closed.Load() {
			t.Errorf("the stream a resync retired: closed %v, reset %v, want closed and never reset", cur.closed.Load(), cur.reset.Load())
		}
	})
}

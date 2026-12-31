package bridge_test

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
)

// TestBR1UnknownPeerCreatesNoState (BR1-3): a frame for a peer the transport does not know creates
// no queue, no sender and no counter, and is reported by a limited warning.
func TestBR1UnknownPeerCreatesNoState(t *testing.T) {
	cases := []struct {
		name string
		kind bridge.Kind
		ids  int
	}{
		{name: "sync to one stranger", kind: bridge.Message, ids: 1},
		{name: "presence to one stranger", kind: bridge.Presence, ids: 1},
		{name: "many identifiers", kind: bridge.Message, ids: 200},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				// A plain memnet node, which refuses a send to a stranger with ErrUnknownPeer, as p2p does.
				var buf syncBuffer
				log := slog.New(slog.NewTextHandler(&buf, nil))
				r := newRouter(memnet.New(1, memnet.Faults{}).Join("a"), log)
				c := newFakeConn(t)
				done := wait(func() { r.Serve(c) })
				for i := range tc.ids {
					peer := transport.PeerID(fmt.Sprintf("stranger-%d", i))
					c.push(mustEncode(t, bridge.Envelope{Kind: tc.kind, Peer: peer, Payload: []byte("x")}))
				}
				synctest.Wait()
				var queues, counts int
				for i := range tc.ids {
					q, n := r.BR1PeerState(transport.PeerID(fmt.Sprintf("stranger-%d", i)))
					if q {
						queues++
					}
					if n {
						counts++
					}
				}
				if queues != 0 || counts != 0 {
					t.Errorf("state for unknown peers: %d queues, %d counters, want none", queues, counts)
				}
				// The drop is said, once for all the identifiers of one interval (BR1-3).
				if got := bytes.Count(buf.bytes(), []byte("level=WARN")); got != 1 {
					t.Errorf("%d warnings for %d frames to unknown peers, want 1:\n%.2000s", got, tc.ids, buf.bytes())
				}
				c.close()
				<-done
			})
		})
	}
}

// TestBR1DepartedPeerStateLeaves (BR1-4): the queue of a peer leaves with its PeerDown, and a late
// frame of the webview for it creates no state again.
func TestBR1DepartedPeerStateLeaves(t *testing.T) {
	cases := []struct {
		name string
		late bool // the webview sends after the departure
		held bool // a message is waiting when the peer leaves
	}{
		{name: "idle queue"},
		{name: "message waiting", held: true},
		{name: "late frame", late: true},
		{name: "waiting and late frame", held: true, late: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				g := newRig(t, "gone", "stays")
				if tc.held {
					g.node.holdPeer("gone")
				}
				g.push(bridge.Message, "gone", 0, 8)
				synctest.Wait()
				if q, _ := g.r.BR1PeerState("gone"); !q {
					t.Fatal("no queue for a connected peer before it leaves")
				}
				g.node.net.Partition("a", "gone")
				synctest.Wait()
				if tc.late {
					g.push(bridge.Message, "gone", 1, 8)
					synctest.Wait()
				}
				if q, _ := g.r.BR1PeerState("gone"); q {
					t.Error("a queue is held for a departed peer")
				}
			})
		})
	}
}

// br1SendSpy is peersHook that also closes sent at the first Send: the sign that a queue was made.
type br1SendSpy struct {
	peersHook
	once *sync.Once
	sent chan struct{}
}

func (s br1SendSpy) Send(ctx context.Context, to transport.PeerID, p []byte) error {
	s.once.Do(func() { close(s.sent) })
	return s.peersHook.Send(ctx, to, p)
}

// TestBR1PeerLeavingDuringTheCheck (BR1-4): the peer leaves after the router read Peers and before
// it made the queue. The check and the creation are one step for stopPeer, so no queue stays.
func TestBR1PeerLeavingDuringTheCheck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var armed bool
		var r *bridge.Router
		var node *linkNode
		checked, sent := make(chan struct{}), make(chan struct{})
		g := newRigOver(t, func(l *linkNode) transport.Transport {
			node = l
			return br1SendSpy{once: new(sync.Once), sent: sent, Transport: l, after: func() {
				if !armed {
					return
				}
				armed = false
				defer close(checked)
				node.net.Partition("a", "gone")
				if !r.BR1QueuesLocked() {
					synctest.Wait() // Run handles the PeerDown before the queue is made
				}
			}}
		}, "gone")
		r = g.r
		armed = true
		g.push(bridge.Message, "gone", 0, 8)
		// Not synctest.Wait: the hook may be in one. A send with no Peers call before it ends the wait too.
		select {
		case <-checked:
		case <-sent:
		}
		select {
		case <-checked:
		default:
			t.Fatal("a queue was made without asking Transport.Peers")
		}
		synctest.Wait()
		if q, _ := r.BR1PeerState("gone"); q {
			t.Error("a queue is held for a departed peer")
		}
	})
}

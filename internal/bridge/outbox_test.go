package bridge_test

import (
	"context"
	"encoding/binary"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
)

// Rules OB-1 to OB-5 of docs/plans/2026-12-01-e2e3e-no-count-reset.md: the router never judges a
// peer from its queue; presence is lossy, sync is bounded in bytes, an overflow keeps the admitted
// prefix and resyncs after the drain. Every test runs on testing/synctest time.

// linkNode is the transport of the router under test: a send to a held peer waits for its release,
// a send to a peer with a rate lasts as long as the bytes take, and what was written is recorded in
// order (the first four bytes of a payload are its number). Resync records the call and replaces
// the connection, as the p2p node's does.
type linkNode struct {
	*memnet.Node
	net *memnet.Network

	mu      sync.Mutex
	hold    map[transport.PeerID]chan struct{}
	rate    map[transport.PeerID]int // bytes per second
	wrote   map[transport.PeerID][]sent
	resyncs []transport.PeerID
	// refuse: Resync reports that no PeerDown will follow.
	refuse bool
}

// sent is one write to a peer.
type sent struct{ seq, size int }

func newLinkNode(n *memnet.Network, id transport.PeerID) *linkNode {
	return &linkNode{
		Node: n.Join(id), net: n,
		hold: map[transport.PeerID]chan struct{}{}, rate: map[transport.PeerID]int{},
		wrote: map[transport.PeerID][]sent{},
	}
}

func (l *linkNode) Send(ctx context.Context, to transport.PeerID, p []byte) error {
	l.mu.Lock()
	held, rate := l.hold[to], l.rate[to]
	l.mu.Unlock()
	if held != nil {
		select {
		case <-held:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if rate > 0 {
		select {
		case <-time.After(time.Duration(len(p)) * time.Second / time.Duration(rate)):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.wrote[to] = append(l.wrote[to], sent{seq: int(binary.BigEndian.Uint32(p)), size: len(p)})
	return nil
}

func (l *linkNode) Resync(who transport.PeerID) bool {
	l.mu.Lock()
	l.resyncs = append(l.resyncs, who)
	refuse := l.refuse
	l.mu.Unlock()
	if refuse {
		return false
	}
	l.net.Partition(l.Local(), who)
	l.net.Link(l.Local(), who)
	return true
}

func (l *linkNode) holdPeer(p transport.PeerID) {
	l.mu.Lock()
	l.hold[p] = make(chan struct{})
	l.mu.Unlock()
}

func (l *linkNode) release(p transport.PeerID) {
	l.mu.Lock()
	close(l.hold[p])
	delete(l.hold, p)
	l.mu.Unlock()
}

func (l *linkNode) setRate(p transport.PeerID, bytesPerSecond int) {
	l.mu.Lock()
	l.rate[p] = bytesPerSecond
	l.mu.Unlock()
}

func (l *linkNode) written(p transport.PeerID) []sent {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.wrote[p])
}

func (l *linkNode) resyncList() []transport.PeerID {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.resyncs)
}

func (l *linkNode) resyncCount() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.resyncs)
}

// rig is a router over a linkNode "a", with a webview attached and the named peers connected.
type rig struct {
	t    *testing.T
	r    *bridge.Router
	c    *fakeConn
	node *linkNode
}

func newRig(t *testing.T, peers ...transport.PeerID) *rig {
	t.Helper()
	return newRigOver(t, func(l *linkNode) transport.Transport { return l }, peers...)
}

// newRigOver is newRig with the router over wrap(node), to hide what the node can do.
func newRigOver(t *testing.T, wrap func(*linkNode) transport.Transport, peers ...transport.PeerID) *rig {
	t.Helper()
	n := memnet.New(1, memnet.Faults{})
	node := newLinkNode(n, "a")
	for _, p := range peers {
		n.Join(p)
	}
	r := newRouter(wrap(node), quietLogger())
	c := newFakeConn(t)
	go func() { _ = r.Run(t.Context()) }()
	go r.Serve(c)
	synctest.Wait()
	for _, p := range peers {
		n.Link("a", p)
		if got := c.next(t); got.Kind != bridge.PeerUp || got.Peer != p {
			t.Fatalf("got %+v, want PeerUp of %s", got, p)
		}
	}
	return &rig{t: t, r: r, c: c, node: node}
}

// push sends the webview frame numbered seq, of size payload bytes, to peer.
func (g *rig) push(kind bridge.Kind, peer transport.PeerID, seq, size int) {
	g.t.Helper()
	payload := make([]byte, size)
	binary.BigEndian.PutUint32(payload, uint32(seq)) // #nosec G115 -- small test numbers.
	g.c.push(mustEncode(g.t, bridge.Envelope{Kind: kind, Peer: peer, Payload: payload}))
}

// events returns the PeerUp and PeerDown frames the webview received since the last call, by peer.
func (g *rig) events() (ups, downs map[transport.PeerID]int) {
	ups, downs = map[transport.PeerID]int{}, map[transport.PeerID]int{}
	for {
		select {
		case b := <-g.c.sent:
			if b[0] == 0 { // a presence barrier reply
				continue
			}
			e, err := bridge.Decode(b)
			if err != nil {
				g.t.Fatalf("Decode(sent frame): %v", err)
			}
			switch e.Kind {
			case bridge.PeerUp:
				ups[e.Peer]++
			case bridge.PeerDown:
				downs[e.Peer]++
			}
		default:
			return ups, downs
		}
	}
}

// seqs returns the numbers written to peer, in order.
func seqs(w []sent) []int {
	out := make([]int, len(w))
	for i, s := range w {
		out[i] = s.seq
	}
	return out
}

// upTo returns 0, 1, … n-1.
func upTo(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}
	return out
}

// Sizes of the rule OB-4 tests: a payload of small bytes costs exactly a sixteenth of the window.
const (
	window = bridge.SyncWindow
	small  = window/16 - 64
	large  = window + window/4 // oversized: alone in its lane
)

// TestOB1BurstNeverResyncsAnHonestPeer (OB-1): 10 000 messages of 100 B wait for a peer whose
// stream is held for ten minutes (1.6 MB with overhead, under the window): the router neither
// drops one, nor resyncs, nor cuts; all arrive, in order, once the peer reads.
func TestOB1BurstNeverResyncsAnHonestPeer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t, "slow", "fast")
		g.node.holdPeer("slow")
		for i := range 10000 {
			g.push(bridge.Message, "slow", i, 100)
		}
		synctest.Wait()
		time.Sleep(10 * time.Minute)
		g.push(bridge.Message, "slow", 10000, 100) // its head has waited ten minutes
		synctest.Wait()
		if n := g.node.resyncCount(); n != 0 {
			t.Errorf("%d resyncs of a peer that only waits, want none", n)
		}
		if _, downs := g.events(); len(downs) != 0 {
			t.Errorf("PeerDown while the peer only waits: %v", downs)
		}
		g.node.release("slow")
		synctest.Wait()
		if got := seqs(g.node.written("slow")); !slices.Equal(got, upTo(10001)) {
			t.Errorf("slow got %d messages (first %v), want 0..10000 in order", len(got), got[:min(len(got), 5)])
		}
		if l := linkTo(t, g.r, "slow"); l.Resets != 0 || l.PresenceDrops != 0 {
			t.Errorf("Resets %d, PresenceDrops %d, want none", l.Resets, l.PresenceDrops)
		}
	})
}

// TestOB1RouterHasNoTimer (OB-1): a message that waits ten minutes is not a reason: no resync, no
// PeerDown, however long it waits and whatever arrives for the peer meanwhile; the router never
// acts by itself.
func TestOB1RouterHasNoTimer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t, "slow")
		g.node.holdPeer("slow")
		g.push(bridge.Message, "slow", 0, 100)
		synctest.Wait()
		time.Sleep(10 * time.Minute)
		if n := g.node.resyncCount(); n != 0 {
			t.Errorf("%d resyncs after ten minutes of waiting, want none", n)
		}
		g.push(bridge.Message, "slow", 1, 100)
		synctest.Wait()
		time.Sleep(10 * time.Minute)
		if l := linkTo(t, g.r, "slow"); l.PendingMsgs != 2 || l.OldestPending < 10*time.Minute {
			t.Errorf("pending %d messages, oldest %v, want 2 waiting since ten minutes", l.PendingMsgs, l.OldestPending)
		}
		if n := g.node.resyncCount(); n != 0 {
			t.Errorf("%d resyncs, want none", n)
		}
		if _, downs := g.events(); len(downs) != 0 {
			t.Errorf("PeerDown of a peer that only waits: %v", downs)
		}
		g.node.release("slow")
		synctest.Wait()
		if got := seqs(g.node.written("slow")); !slices.Equal(got, []int{0, 1}) {
			t.Errorf("slow got %v, want [0 1]", got)
		}
	})
}

// TestOB3PresenceBurstOnASlowLink (OB-3): over a 2 KiB/s link, 200 presence messages of 2 KiB a
// second and a 200 B sync message every 100 ms for a minute: presence beyond its bound is dropped
// and counted, never charged to the sync bound, never a resync; every sync message arrives, in
// order.
func TestOB3PresenceBurstOnASlowLink(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t, "slow")
		g.node.setRate("slow", 2<<10)
		const syncs, presenceSize, syncSize = 600, 2 << 10, 200
		for i := range syncs {
			for range 20 {
				g.push(bridge.Presence, "slow", 1<<20, presenceSize)
			}
			g.push(bridge.Message, "slow", i, syncSize)
			time.Sleep(100 * time.Millisecond)
		}
		synctest.Wait()
		time.Sleep(10 * time.Minute) // the link drains
		if n := g.node.resyncCount(); n != 0 {
			t.Errorf("%d resyncs under a presence burst, want none", n)
		}
		var got []int
		for _, w := range g.node.written("slow") {
			if w.size == syncSize {
				got = append(got, w.seq)
			}
		}
		if !slices.Equal(got, upTo(syncs)) {
			t.Errorf("slow got %d sync messages, want 0..%d in order", len(got), syncs-1)
		}
		l := linkTo(t, g.r, "slow")
		if l.PresenceDrops == 0 {
			t.Error("no presence drop counted though the link is slower than the presence")
		}
		if l.Resets != 0 {
			t.Errorf("Resets = %d, want 0", l.Resets)
		}
		if _, downs := g.events(); len(downs) != 0 {
			t.Errorf("PeerDown under a presence burst: %v", downs)
		}
	})
}

// TestOB4BoundIsBytesPlusOverhead (OB-4): sync messages whose payloads and 64 B overhead add up to
// exactly the window all wait; one byte more does not fit.
func TestOB4BoundIsBytesPlusOverhead(t *testing.T) {
	t.Run("exactly the window", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			g := newRig(t, "slow")
			g.node.holdPeer("slow")
			for i := range 16 {
				g.push(bridge.Message, "slow", i, small)
			}
			synctest.Wait()
			g.node.release("slow")
			synctest.Wait()
			if got := seqs(g.node.written("slow")); !slices.Equal(got, upTo(16)) {
				t.Errorf("slow got %v, want 0..15", got)
			}
			if n := g.node.resyncCount(); n != 0 {
				t.Errorf("%d resyncs for a queue of exactly the window, want none", n)
			}
		})
	})
	t.Run("one byte more", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			g := newRig(t, "slow")
			g.node.holdPeer("slow")
			for i := range 15 {
				g.push(bridge.Message, "slow", i, small)
			}
			g.push(bridge.Message, "slow", 15, small+1)
			synctest.Wait()
			g.node.release("slow")
			synctest.Wait()
			if got := seqs(g.node.written("slow")); !slices.Equal(got, upTo(15)) {
				t.Errorf("slow got %v, want 0..14: the message that does not fit is dropped", got)
			}
			if n := g.node.resyncCount(); n != 1 {
				t.Errorf("%d resyncs, want one once the queue is drained", n)
			}
		})
	})
}

// TestOB4OversizedWaitsAlone (OB-4): one message over the window waits besides a full window of
// small ones, and the next oversized one is accepted as soon as it is sent.
func TestOB4OversizedWaitsAlone(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t, "slow")
		g.node.holdPeer("slow")
		g.push(bridge.Message, "slow", 0, large)
		for i := range 16 {
			g.push(bridge.Message, "slow", 1+i, small)
		}
		synctest.Wait()
		g.node.release("slow")
		synctest.Wait()
		if got := seqs(g.node.written("slow")); !slices.Equal(got, upTo(17)) {
			t.Errorf("slow got %v, want 0..16 in order", got)
		}
		g.push(bridge.Message, "slow", 17, large)
		synctest.Wait()
		if got := seqs(g.node.written("slow")); !slices.Equal(got, upTo(18)) {
			t.Errorf("slow got %v after a second oversized message, want 0..17", got)
		}
		if n := g.node.resyncCount(); n != 0 {
			t.Errorf("%d resyncs, want none", n)
		}
	})
}

// TestOB5OverflowResyncsAfterTheDrain (OB-5): a message beyond the window is dropped, nothing
// admitted is canceled, the router goes on with the other peer, and once the prefix is delivered
// the peer is resynced, once; the later frames of the ending epoch are dropped.
func TestOB5OverflowResyncsAfterTheDrain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t, "slow", "fast")
		g.node.holdPeer("slow")
		for i := range 16 {
			g.push(bridge.Message, "slow", i, small) // exactly the window
		}
		g.push(bridge.Message, "slow", 16, small) // does not fit
		g.push(bridge.Message, "slow", 17, 100)   // the ending epoch: dropped
		g.push(bridge.Message, "fast", 0, 100)
		synctest.Wait()
		if got := seqs(g.node.written("fast")); !slices.Equal(got, []int{0}) {
			t.Fatalf("fast got %v behind a full queue, want [0]", got)
		}
		if n := g.node.resyncCount(); n != 0 {
			t.Fatalf("%d resyncs before the queue is drained, want none", n)
		}
		g.node.release("slow")
		synctest.Wait()
		if got := seqs(g.node.written("slow")); !slices.Equal(got, upTo(16)) {
			t.Errorf("slow got %v, want the admitted prefix 0..15", got)
		}
		if got := g.node.resyncList(); !slices.Equal(got, []transport.PeerID{"slow"}) {
			t.Errorf("resynced %v, want [slow] once", got)
		}
		ups, downs := g.events()
		if ups["slow"] != 1 || downs["slow"] != 1 || ups["fast"] != 0 || downs["fast"] != 0 {
			t.Errorf("PeerUp %v PeerDown %v, want one cycle of slow and none of fast", ups, downs)
		}
		if l := linkTo(t, g.r, "slow"); l.Resets != 1 || l.OwedDrops != 1 {
			t.Errorf("Resets = %d, OwedDrops = %d, want 1 resync and 1 frame dropped while owed", l.Resets, l.OwedDrops)
		}
		g.push(bridge.Message, "slow", 100, 100) // the new epoch
		synctest.Wait()
		if got := seqs(g.node.written("slow")); !slices.Equal(got, append(upTo(16), 100)) {
			t.Errorf("slow got %v after the resync, want the prefix then 100", got)
		}
	})
}

// TestOB5SecondLargeIsNeverSilent (OB-5): a second oversized message, while one waits, is dropped
// like any message that does not fit, and the peer is resynced after the drain, never left lacking
// it silently.
func TestOB5SecondLargeIsNeverSilent(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t, "slow")
		g.node.holdPeer("slow")
		g.push(bridge.Message, "slow", 0, large)
		g.push(bridge.Message, "slow", 1, large)
		synctest.Wait()
		g.node.release("slow")
		synctest.Wait()
		if got := seqs(g.node.written("slow")); !slices.Equal(got, []int{0}) {
			t.Errorf("slow got %v, want [0]: the second oversized message waits for the resync", got)
		}
		if n := g.node.resyncCount(); n != 1 {
			t.Errorf("%d resyncs, want 1: nothing is lost silently", n)
		}
		if ups, downs := g.events(); ups["slow"] != 1 || downs["slow"] != 1 {
			t.Errorf("PeerUp %v PeerDown %v, want one cycle of slow", ups, downs)
		}
	})
}

// refused is the OB-5 scenario of an overflow whose resync the transport cannot promise (Resync
// reports false, or the transport has no Resync): the router ends the epoch itself, as a PeerDown
// then a PeerUp to the webview, and the peer's next frame starts a fresh queue.
func testResyncNotPromised(t *testing.T, g *rig) {
	t.Helper()
	g.node.holdPeer("slow")
	for i := range 16 {
		g.push(bridge.Message, "slow", i, small)
	}
	g.push(bridge.Message, "slow", 16, small) // does not fit: the peer is owed
	synctest.Wait()
	g.node.release("slow")
	synctest.Wait()
	if got := seqs(g.node.written("slow")); !slices.Equal(got, upTo(16)) {
		t.Errorf("slow got %v, want the admitted prefix 0..15", got)
	}
	ups, downs := g.events()
	if ups["slow"] != 1 || downs["slow"] != 1 {
		t.Errorf("PeerUp %v PeerDown %v, want the router to end the epoch with one cycle of slow", ups, downs)
	}
	g.push(bridge.Message, "slow", 100, 100) // not dropped as « owed » for ever
	synctest.Wait()
	if got := seqs(g.node.written("slow")); !slices.Equal(got, append(upTo(16), 100)) {
		t.Errorf("slow got %v, want the prefix then 100: the peer stayed owed", got)
	}
}

// TestOB5ResyncRefusedEndsTheEpoch: Resync reports that no PeerDown follows.
func TestOB5ResyncRefusedEndsTheEpoch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t, "slow")
		g.node.mu.Lock()
		g.node.refuse = true
		g.node.mu.Unlock()
		testResyncNotPromised(t, g)
		if n := g.node.resyncCount(); n != 1 {
			t.Errorf("%d resyncs asked, want 1", n)
		}
	})
}

// TestOB5TransportWithoutResyncEndsTheEpoch: the transport has no Resync at all.
func TestOB5TransportWithoutResyncEndsTheEpoch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRigOver(t, func(l *linkNode) transport.Transport { return struct{ transport.Transport }{l} }, "slow")
		testResyncNotPromised(t, g)
	})
}

// TestOB3PresenceWhileOwedDoesNotStarveTheResync: presence that arrives faster than a slow link
// sends it never lets the queue empty; once the peer is owed it is dropped (and counted), so the
// drain ends and the one resync runs while the presence goes on.
func TestOB3PresenceWhileOwedDoesNotStarveTheResync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t, "slow")
		g.node.setRate("slow", 1<<20)
		for i := range 16 {
			g.push(bridge.Message, "slow", i, small)
		}
		g.push(bridge.Message, "slow", 16, small) // overflow: the peer is owed
		for range 60 * 16 {                       // 16 presence of 100 KiB a second for a minute: more than the link sends
			g.push(bridge.Presence, "slow", 1<<20, 60<<10)
			time.Sleep(time.Second / 32)
		}
		synctest.Wait()
		if got := g.node.resyncList(); !slices.Equal(got, []transport.PeerID{"slow"}) {
			t.Errorf("resynced %v while presence goes on, want [slow] once", got)
		}
		if l := linkTo(t, g.r, "slow"); l.PresenceDrops == 0 {
			t.Error("no presence drop counted while the peer is owed")
		}
	})
}

// TestOB3BarrierFailsAfterPresenceDrop: a presence message dropped before a barrier makes the
// barrier report failure (the close-time goodbye may be the one lost); the next barrier, after
// frames that were all admitted, succeeds.
func TestOB3BarrierFailsAfterPresenceDrop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := newRig(t, "slow")
		g.node.holdPeer("slow")
		barrier := func(token byte) []byte {
			g.c.push([]byte{0, 0, 0, 0, token})
			synctest.Wait()
			g.node.release("slow")
			synctest.Wait()
			for {
				select {
				case b := <-g.c.sent:
					if b[0] == 0 {
						return b
					}
				default:
					t.Fatalf("no reply to barrier %d", token)
				}
			}
		}
		for range bridge.PresenceMsgs + 1 { // one beyond the bound is dropped
			g.push(bridge.Presence, "slow", 1<<20, 100)
		}
		if got := barrier(1); len(got) != 6 || got[5] != 1 {
			t.Errorf("barrier after a presence drop replied %v, want failure (6 bytes ending in 1)", got)
		}
		g.node.holdPeer("slow")
		g.push(bridge.Presence, "slow", 1<<20, 100)
		if got := barrier(2); len(got) != 5 {
			t.Errorf("barrier with nothing dropped since replied %v, want success (5 bytes)", got)
		}
	})
}

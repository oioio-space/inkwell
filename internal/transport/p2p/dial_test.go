package p2p_test

import (
	"encoding/binary"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
)

// TestWantLateStart: a peer that is not there yet is found once it shows up,
// however long the node waited for it.
func TestWantLateStart(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		a := nn.node(t, 1, p2p.Options{Relays: relays})
		b := idOf(key(2))
		a.Want(map[transport.PeerID][]string{b: {"/ip4/2.2.2.1/udp/8000/quic-v1"}})
		time.Sleep(40 * time.Second)
		expectQuietFor(t, a, quiet)

		late := nn.node(t, 2, p2p.Options{Relays: relays})
		expectEventWithin(t, a, transport.PeerUp, b, 90*time.Second)
		expectEventWithin(t, late, transport.PeerUp, a.Local(), wait)
	})
}

// TestWantStopsAndDrop: a peer that is no longer wanted, or was dropped, is not
// dialed again.
func TestWantStopsAndDrop(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		bID := idOf(key(2))
		var revoked atomic.Bool
		a := nn.node(t, 1, p2p.Options{Relays: relays, Admit: func(id transport.PeerID) bool { return !revoked.Load() || id != bID }})
		b := nn.node(t, 2, p2p.Options{Relays: relays})
		a.Want(map[transport.PeerID][]string{b.Local(): nil, "nobody": nil, a.Local(): nil})
		expectUp(t, a, b)

		// Dropping a revoked peer closes the link and cancels the want: it
		// stays closed, even once the peer is admitted again.
		revoked.Store(true)
		a.Drop(b.Local())
		expectEvent(t, a, transport.PeerDown, b.Local())
		expectEvent(t, b, transport.PeerDown, a.Local())
		revoked.Store(false)
		expectQuietFor(t, a, 3*time.Minute)

		// Wanted again, it is dialed; no longer wanted, it is left alone.
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
		expectEventWithin(t, a, transport.PeerUp, b.Local(), wait)
		expectEventWithin(t, b, transport.PeerUp, a.Local(), wait)
		a.Want(nil)
		expectQuietFor(t, a, time.Minute)
		if got := a.Peers(); len(got) != 1 {
			t.Errorf("a.Peers() = %v after Want(nil), want the connection left alone", got)
		}
	})
}

// TestAddressChangeRetriesNow: after a long wait the retries are a minute
// apart, but a change of the node's own address (it moved to another network)
// retries at once.
func TestAddressChangeRetriesNow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		a := nn.node(t, 1, p2p.Options{Relays: relays})
		a.Want(map[transport.PeerID][]string{idOf(key(2)): nil})
		time.Sleep(150 * time.Second) // the backoff is at its longest

		b := nn.node(t, 2, p2p.Options{Relays: relays})
		time.Sleep(time.Second) // b reserves a slot on the relay
		nn.roam(a.end)
		expectEventWithin(t, a, transport.PeerUp, b.Local(), 20*time.Second)
	})
}

// TestRefusedPeerIsNotHammered: a peer that drops our connection as soon as it
// is made is retried with a growing delay, not in a loop.
func TestRefusedPeerIsNotHammered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		friend := idOf(key(3))
		a := nn.nodeAt(t, 1, true, p2p.Options{Admit: func(id transport.PeerID) bool { return id == friend }})
		stranger := nn.nodeAt(t, 2, true, p2p.Options{})
		var made atomic.Int32
		stranger.Host().Network().Notify(&network.NotifyBundle{ConnectedF: func(network.Network, network.Conn) { made.Add(1) }})

		stranger.Want(map[transport.PeerID][]string{a.Local(): a.Addrs()})
		time.Sleep(3 * time.Minute)
		// 1 s, 2 s, 4 s… up to a minute: about 8 attempts in 3 minutes.
		if got := made.Load(); got < 2 || got > 12 {
			t.Errorf("the stranger made %d connections in 3 minutes, want a few with growing delays", got)
		}
	})
}

// evKey names an event for a set of events still expected.
type evKey struct {
	kind transport.Kind
	peer transport.PeerID
}

// TestOB6ResyncIsPacedNeverRefused (rule OB-6, spec §7.3): the resyncs of a peer on one connection
// run once per 2 s, doubling (2, 4, 8, 16 s between five), never earlier; while one waits the peer
// stays admitted, and a stranger of the invitation window stays let in (admitted, with no project session of its own).
func TestOB6ResyncIsPacedNeverRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		friend := idOf(key(2))
		a := nn.node(t, 1, p2p.Options{Relays: relays, Admit: func(id transport.PeerID) bool { return id == friend }})
		b := nn.node(t, 2, p2p.Options{Relays: relays})
		c := nn.node(t, 3, strangerOpts(p2p.Options{Relays: relays}))
		a.SetOpen(time.Now().Add(time.Hour)) // an invitation is open
		c.SetOpen(time.Now().Add(time.Hour)) // the stranger, who takes no one for a member, lets a connect
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
		expectUp(t, a, b)

		gaps := []time.Duration{0, 2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
		var last time.Time
		for i, gap := range gaps {
			a.Resync(b.Local())
			if i == 1 { // the resync waits for its cadence: the stranger meets it
				c.Want(map[transport.PeerID][]string{a.Local(): nil})
			}
			pending := map[evKey]bool{
				{transport.PeerDown, b.Local()}: true,
				{transport.PeerUp, b.Local()}:   true,
			}
			for len(pending) > 0 {
				ev := recvWithin(t, a, 20*time.Second)
				if ev.Kind == transport.PeerDown && ev.Peer == b.Local() {
					if now := time.Now(); i > 0 && (now.Sub(last) < gap || now.Sub(last) > gap+time.Second) {
						t.Errorf("resync %d ran %v after the previous, want %v", i, now.Sub(last), gap)
					}
					last = time.Now()
					if !a.Admitted(b.Local()) || !a.Admitted(c.Local()) {
						t.Errorf("resync %d: the peer or the invited stranger is refused while the cadence holds", i)
					}
				}
				delete(pending, evKey{ev.Kind, ev.Peer})
			}
		}
	})
}

// resyncCycle waits for the PeerDown and the PeerUp that follow a resync of b at a, and returns
// the time of the PeerDown.
func resyncCycle(t *testing.T, a *simNode, b transport.PeerID) time.Time {
	t.Helper()
	expectEventWithin(t, a, transport.PeerDown, b, 90*time.Second)
	at := time.Now()
	expectEventWithin(t, a, transport.PeerUp, b, 20*time.Second)
	return at
}

// TestOB6ResyncSaysWhetherAPeerDownFollows: Resync reports true for a connected peer and false for
// a peer the node does not know and for itself, so that the bridge ends the epoch when no PeerDown
// will come.
func TestOB6ResyncSaysWhetherAPeerDownFollows(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		a := nn.node(t, 1, p2p.Options{Relays: relays})
		b := nn.node(t, 2, p2p.Options{Relays: relays})
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
		expectUp(t, a, b)
		if !a.Resync(b.Local()) {
			t.Error("Resync(connected peer) = false, want true: its PeerDown follows")
		}
		if a.Resync(idOf(key(9))) || a.Resync(a.Local()) || a.Resync("not a peer") {
			t.Error("Resync of an unknown peer, of itself or of a bad name = true, want false")
		}
	})
}

// TestOB6ResyncKeepsWhatWasWritten (OB-5, spec §16.3 « rien d'admis n'est annulé »): the stream a
// resync replaces is closed, not reset, so the frames already written to it all reach the peer, in
// order, before the restart.
func TestOB6ResyncKeepsWhatWasWritten(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		a := nn.node(t, 1, p2p.Options{Relays: relays})
		b := nn.node(t, 2, p2p.Options{Relays: relays})
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
		expectUp(t, a, b)
		const frames = 300
		for i := range frames {
			p := make([]byte, 1000)
			binary.BigEndian.PutUint32(p, uint32(i)) // #nosec G115 -- small.
			if err := a.Send(t.Context(), b.Local(), p); err != nil {
				t.Fatal(err)
			}
		}
		a.Resync(b.Local())
		for want := 0; want < frames; {
			ev := recvWithin(t, b, 30*time.Second)
			if ev.Kind != transport.Message {
				continue
			}
			if got := int(binary.BigEndian.Uint32(ev.Payload)); got != want {
				t.Fatalf("b received frame %d, want %d: the resync cut what was written", got, want)
			}
			want++
		}
	})
}

// TestOB6AsksDuringOneWaitMakeOneResync: any number of asks while a resync waits for its cadence
// are that one resync.
func TestOB6AsksDuringOneWaitMakeOneResync(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		a := nn.node(t, 1, p2p.Options{Relays: relays})
		b := nn.node(t, 2, p2p.Options{Relays: relays})
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
		expectUp(t, a, b)
		a.Resync(b.Local())
		resyncCycle(t, a, b.Local())
		for range 5 {
			a.Resync(b.Local()) // all within the 2 s the cadence holds
		}
		resyncCycle(t, a, b.Local())
		expectQuietFor(t, a, 30*time.Second) // no second one
	})
}

// TestOB6CadenceCapsAtAMinuteAndFallsBackAfterQuiet: the gap doubles from 2 s to a minute and stays
// there, and ten quiet minutes bring it back to 2 s (spec §7.3, rules I and R).
func TestOB6CadenceCapsAtAMinuteAndFallsBackAfterQuiet(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		a := nn.node(t, 1, p2p.Options{Relays: relays})
		b := nn.node(t, 2, p2p.Options{Relays: relays})
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
		expectUp(t, a, b)
		check := func(gaps ...time.Duration) {
			t.Helper()
			var last time.Time
			for i, gap := range gaps {
				a.Resync(b.Local())
				at := resyncCycle(t, a, b.Local())
				if i > 0 && (at.Sub(last) < gap || at.Sub(last) > gap+time.Second) {
					t.Errorf("resync %d ran %v after the previous, want %v", i, at.Sub(last), gap)
				}
				last = at
			}
		}
		check(0, 2*time.Second, 4*time.Second, 8*time.Second, 16*time.Second, 32*time.Second, time.Minute, time.Minute)
		time.Sleep(11 * time.Minute) // quiet
		check(0, 2*time.Second)
	})
}

// TestOB6PendingResyncIsMootAfterAPeerDown: a resync waiting for its cadence does not run if the
// peer went down and up meanwhile: the webview already started afresh.
func TestOB6PendingResyncIsMootAfterAPeerDown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		a := nn.node(t, 1, p2p.Options{Relays: relays})
		b := nn.node(t, 2, p2p.Options{Relays: relays})
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
		expectUp(t, a, b)
		a.Resync(b.Local())
		resyncCycle(t, a, b.Local())
		a.Resync(b.Local()) // waits 2 s
		a.Hangup(b.Local())
		resyncCycle(t, a, b.Local()) // the connection came back
		expectQuietFor(t, a, 30*time.Second)
	})
}

// TestOB6CadenceIsForgottenWhenThePeerSettles: a peer that is gone for good leaves no cadence.
func TestOB6CadenceIsForgottenWhenThePeerSettles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		a := nn.node(t, 1, p2p.Options{Relays: relays})
		aID := idOf(key(1))
		var revoked atomic.Bool
		b := nn.node(t, 2, p2p.Options{Relays: relays, Admit: func(id transport.PeerID) bool { return !revoked.Load() || id != aID }})
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
		expectUp(t, a, b)
		a.Resync(b.Local())
		resyncCycle(t, a, b.Local())
		if got := a.PacedPeers(); got != 1 {
			t.Fatalf("%d cadences after a resync, want 1", got)
		}
		a.Want(nil)
		// Gone for good: b revokes a, then drops it (Node.Drop: an admitted peer may reconnect at once, and a dial
		// b started before the Drop can still land).
		revoked.Store(true)
		b.Drop(a.Local())
		expectEventWithin(t, a, transport.PeerDown, b.Local(), wait)
		time.Sleep(time.Minute)
		if got := a.PacedPeers(); got != 0 {
			t.Errorf("%d cadences once the peer is gone, want 0", got)
		}
	})
}

// TestOB6ResyncWithNoStreamIsAnnouncedByTheNextOpening: a resync asked while the stream is being
// replaced makes the next opening announce the peer down, then up, once; a later opening does not.
func TestOB6ResyncWithNoStreamIsAnnouncedByTheNextOpening(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		a := nn.node(t, 1, p2p.Options{Relays: relays})
		b := nn.node(t, 2, p2p.Options{Relays: relays})
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
		expectUp(t, a, b)

		a.LoseOut(b.Local())      // the stream is gone, the peer stays announced
		if !a.Resync(b.Local()) { // no stream to close: the opening is the restart
			t.Fatal("Resync with no stream open = false, want true")
		}
		resyncCycle(t, a, b.Local())
		expectQuietFor(t, a, 30*time.Second) // exactly once

		a.LoseOut(b.Local()) // a later opening, no resync asked
		expectQuietFor(t, a, 30*time.Second)
	})
}

// TestOB5ResyncDuringMoveRetirement (OB-5): frame 0 goes on the relayed stream while b does not
// read (its sync lane is stalled); the stream moves to a direct connection, and the relayed one
// stays retiring while b holds its unread frame. Frames 1..20 go on the direct stream, then a resync
// retires it inside that window. Once b reads again every frame reaches it, in order: the resync's
// stream is closed, not reset, though the one retiring slot is taken.
func TestOB5ResyncDuringMoveRetirement(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(1)
		relays := nn.relay(t, p2p.RelayOptions{})
		a := nn.node(t, 1, p2p.Options{Relays: relays})
		b := nn.node(t, 2, p2p.Options{Relays: relays})
		a.Want(map[transport.PeerID][]string{b.Local(): nil})
		expectUp(t, a, b)
		if d, ok := a.OutDirect(b.Local()); !ok || d {
			t.Fatal("the stream is already direct before the first frame: the move cannot be observed")
		}
		if !b.StallLane("sync") {
			t.Fatal("StallLane")
		}
		send := func(i int) {
			t.Helper()
			p := make([]byte, 1000)
			binary.BigEndian.PutUint32(p, uint32(i)) // #nosec G115 -- small.
			if err := a.Send(t.Context(), b.Local(), p); err != nil {
				t.Fatal(err)
			}
		}
		send(0)
		deadline := time.Now().Add(time.Minute)
		for {
			if d, ok := a.OutDirect(b.Local()); ok && d {
				break
			}
			if time.Now().After(deadline) {
				t.Fatal("the stream did not move to a direct connection within a minute")
			}
			time.Sleep(10 * time.Millisecond)
		}
		const frames = 21
		for i := 1; i < frames; i++ {
			send(i)
		}
		a.Resync(b.Local())
		time.Sleep(time.Second)
		b.ResumeLane("sync")
		for want := 0; want < frames; {
			ev := recvWithin(t, b, 30*time.Second)
			if ev.Kind != transport.Message {
				continue
			}
			if got := int(binary.BigEndian.Uint32(ev.Payload)); got != want {
				t.Fatalf("b received frame %d, want %d: the resync cut what was written", got, want)
			}
			want++
		}
	})
}

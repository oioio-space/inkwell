package p2p_test

// Block NI2br (rule P-18 of spec §8.7.3 and §8.7.5, rule L of §5.5; plan docs/plans/2026-12-08-ni2b-inbound-pause.md;
// model docs/protocol/tla/NoSilentLoss.tla; gate gates/NI2br.toml, criterion go-named): whoever sees a loss restarts
// its own session, and the handshake restarts the other side. The tests run a real node, b, against raw libp2p hosts
// of one identity (key 3), or against another node, on the simulated network (real quic-go) and controlled time. A
// restart is seen as b's PeerDown, then PeerUp, about the peer.

import (
	"bytes"
	"io"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/libp2p/go-libp2p/core/host"
	"github.com/libp2p/go-libp2p/core/network"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/frame"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/protocol/syncack"
)

const (
	ni2brSilent = "NI2br silent loss"
	ni2brEcho   = "NI2br restart without a loss"
)

// ni2brScene is a node b, announcing the raw host sc.raw (key 3, on end1) that opens the streams of the test; with
// two, a second raw host of the same identity (key 3, another address) holds a second connection to b.
type ni2brScene struct {
	*laneScene
	end1 *natEnd
	h2   host.Host // the second connection's host, nil unless two
}

func newNI2brScene(t *testing.T, seed uint64, two bool, configure ...func(*p2p.Options)) *ni2brScene {
	t.Helper()
	nn := newNatNet(seed)
	nn.setJitter(1)
	var o p2p.Options
	for _, f := range configure {
		f(&o)
	}
	b := nn.nodeAt(t, 2, true, o)
	end1 := nn.newEnd(13, true)
	raw := nn.rawHostOn(t, 3, end1)
	serve(raw, p2p.ProtocolSync, ackByte)
	sc := &ni2brScene{laneScene: &laneScene{nn: nn, b: b, raw: raw, bID: libp2pID(t, b), lane: "sync", proto: p2p.ProtocolSync}, end1: end1}
	dialNode(t, raw, b)
	expectEventWithin(t, b, transport.PeerUp, nameOf(raw), wait)
	if two {
		sc.h2 = nn.rawHostOn(t, 3, nn.newEnd(14, true))
		serve(sc.h2, p2p.ProtocolSync, ackByte)
		dialNode(t, sc.h2, b)
		within(t, wait, func() bool { return len(b.Host().Network().ConnsToPeer(raw.ID())) == 2 }, "b holds no second connection")
	}
	sc.ev = record(t, b)
	sc.rec = sc.ev
	return sc
}

// restarted waits until b restarted its session with the peer n times: n PeerDown, each followed by its PeerUp.
func (sc *ni2brScene) restarted(t *testing.T, n int, d time.Duration, what string) {
	t.Helper()
	within(t, d, func() bool {
		ups, downs := events(sc.ev, sc.peer())
		return ups >= n && downs >= n
	}, ni2brSilent+": "+what)
	ups, downs := events(sc.ev, sc.peer())
	if ups != n || downs != n {
		t.Errorf("%s: %s: %d PeerUp and %d PeerDown, want %d of each (one restart per loss)", ni2brEcho, what, ups, downs, n)
	}
	d0, u0 := sc.ev.of(transport.PeerDown, sc.peer()), sc.ev.of(transport.PeerUp, sc.peer())
	for i := range min(len(d0), len(u0)) {
		if u0[i].at.Before(d0[i].at) {
			t.Errorf("restart %d: PeerUp at %v before its PeerDown at %v", i, u0[i].at, d0[i].at)
		}
	}
}

// quiet fails if b restarted its session with the peer within d.
func (sc *ni2brScene) quiet(t *testing.T, d time.Duration, what string) {
	t.Helper()
	time.Sleep(d)
	if ups, downs := events(sc.ev, sc.peer()); ups+downs > 0 {
		t.Errorf("%s: %s: %d PeerUp and %d PeerDown, want none", ni2brEcho, what, ups, downs)
	}
}

// delivered waits until b delivered n messages of the peer.
func (sc *ni2brScene) delivered(t *testing.T, n int) {
	t.Helper()
	within(t, wait, func() bool { return len(sc.msgs()) >= n }, "b delivered fewer frames than the peer wrote")
}

// TestNI2brConnLostReceiverRestarts is P-18 (§8.7.5) for a stream lost with its connection while another connection of
// the peer lives: the receiver restarts its own session. other_alive: a delivering stream, its connection closed;
// supersede: the peer's older connection falls silent and rule P-15 closes it once a newer one is acknowledged;
// waiting: only a stream that waits for its turn is lost.
func TestNI2brConnLostReceiverRestarts(t *testing.T) {
	t.Run("other_alive", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			sc := newNI2brScene(t, 2101, true)
			s := sc.open(t)
			frames(t, s, numbered(1, 64)...)
			sc.delivered(t, 1)
			sc.quiet(t, time.Second, "before the loss")
			_ = sc.raw.Network().ClosePeer(sc.bID) // the first connection only: the other host holds the second
			sc.restarted(t, 1, 10*time.Second, "a delivering stream lost with its connection, another alive")
		})
	})
	t.Run("supersede", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			sc := newNI2brScene(t, 2102, false)
			s := sc.open(t)
			frames(t, s, numbered(1, 64)...)
			sc.delivered(t, 1)
			sc.nn.setBlackout(sc.end1, true) // the first connection is dead, and nobody told b
			sc.h2 = sc.nn.rawHostOn(t, 3, sc.nn.newEnd(14, true))
			serve(sc.h2, p2p.ProtocolSync, ackByte)
			dialNode(t, sc.h2, sc.b)
			if _, err := openAckedOn(t, sc.h2, sc.bID, p2p.ProtocolSync); err != nil { // the newer connection is acknowledged
				t.Fatal(err)
			}
			sc.restarted(t, 1, syncack.ProofWindow+20*time.Second, "a stream lost to rule P-15's close of its silent connection")
		})
	})
	t.Run("waiting", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			sc := newNI2brScene(t, 2103, true)
			head, err := openAckedOn(t, sc.h2, sc.bID, p2p.ProtocolSync) // the head, on the live connection
			if err != nil {
				t.Fatal(err)
			}
			frames(t, head, numbered(1, 64)...)
			sc.delivered(t, 1)
			w := sc.open(t) // behind it, on the first connection: it waits for its turn
			frames(t, w, numbered(1, 64)...)
			within(t, time.Second, func() bool { return sc.places() == 2 }, "the second stream holds no place")
			_ = sc.raw.Network().ClosePeer(sc.bID)
			sc.restarted(t, 1, 10*time.Second, "a stream that waits for its turn, lost with its connection")
		})
	})
}

// TestNI2brResetAfterAckReceiverRestarts is P-18 for an accepted stream reset after its ACK, by either end: a reset
// discards what was unread, so the receiver restarts its own session. by_writer: the peer resets it (a failed write);
// by_reader: the receiver resets it itself.
func TestNI2brResetAfterAckReceiverRestarts(t *testing.T) {
	t.Run("by_writer", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			sc := newNI2brScene(t, 2111, false)
			s := sc.open(t)
			frames(t, s, numbered(2, 64)...)
			sc.delivered(t, 2)
			_ = s.Reset()
			sc.restarted(t, 1, 10*time.Second, "a stream reset by the peer after its ACK")
		})
	})
	t.Run("by_reader", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			held := make(chan network.Stream, 4)
			sc := newNI2brScene(t, 2112, false, func(o *p2p.Options) {
				p2p.SetAckHold(o, func(lane string, s network.Stream) {
					if lane == "sync" {
						held <- s
					}
				})
			})
			s := sc.open(t)
			frames(t, s, numbered(2, 64)...)
			sc.delivered(t, 2)
			_ = (<-held).Reset() // b's own end of the stream
			sc.restarted(t, 1, 10*time.Second, "a stream reset by the receiver after its ACK")
		})
	})
}

// TestNI2brMovedTailLostReceiverRestarts is P-18 for the unread tail of a stream the peer FINed (after a move to a
// direct connection): its connection is lost before b read the tail, so only b sees the loss, and restarts. After
// the handshake, what the peer writes afresh reaches b.
func TestNI2brMovedTailLostReceiverRestarts(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sc := newNI2brScene(t, 2121, true)
		if !sc.b.StallLane("sync") {
			t.Fatal("the sync lane's budget is not free")
		}
		s := sc.open(t)
		want := numbered(3, 64)
		frames(t, s, want...)
		if err := s.CloseWrite(); err != nil { // the FIN comes behind a tail b has not read
			t.Fatal(err)
		}
		time.Sleep(time.Second)
		if got := len(sc.msgs()); got != 0 {
			t.Fatalf("%d frames delivered while the lane was stalled", got)
		}
		_ = sc.raw.Network().ClosePeer(sc.bID) // the relayed connection is cut
		sc.restarted(t, 1, 10*time.Second, "the unread tail of a FINed stream, lost with its connection")
		sc.b.ResumeLane("sync")
		hs, err := openAckedOn(t, sc.h2, sc.bID, p2p.ProtocolSync) // the handshake restarted the peer: it writes afresh
		if err != nil {
			t.Fatal(err)
		}
		frames(t, hs, want...)
		inOrder(t, sc.msgsAfter(t, len(want)), want, "after the restart")
	})
}

// msgsAfter waits for n messages of the peer and returns them.
func (sc *ni2brScene) msgsAfter(t *testing.T, n int) []recorded {
	t.Helper()
	sc.delivered(t, n)
	return sc.msgs()
}

// TestNI2brDropWhileDownEndsInPeerUp: a frame read while the peer is not announced is dropped (rule P-12), only between
// the reader's PeerDown and its PeerUp; what the peer writes after the PeerUp is delivered.
func TestNI2brDropWhileDownEndsInPeerUp(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sc := newNI2brScene(t, 2131, false)
		var slow atomic.Bool
		sc.raw.SetStreamHandler(p2p.ProtocolSync, func(s network.Stream) { // b's session: the ACK of a restart comes late
			if slow.Load() {
				time.Sleep(3 * time.Second)
			}
			_, _ = s.Write([]byte{ackByte})
			_, _ = io.Copy(io.Discard, s)
			_ = s.Reset()
		})
		s := sc.open(t)
		before, during, after := []byte("before"), []byte("during"), []byte("after")
		frames(t, s, before)
		sc.delivered(t, 1)

		slow.Store(true)
		if !sc.b.Resync(sc.peer()) {
			t.Fatal("Resync = false, want a restart")
		}
		within(t, time.Second, func() bool { _, downs := events(sc.ev, sc.peer()); return downs == 1 }, "no PeerDown for the restart")
		frames(t, s, during) // read while the peer is not announced
		time.Sleep(time.Second)
		if ups, _ := events(sc.ev, sc.peer()); ups != 0 {
			t.Fatalf("PeerUp before the new ACK (%d)", ups)
		}
		within(t, 10*time.Second, func() bool { ups, _ := events(sc.ev, sc.peer()); return ups == 1 }, "the restart's window never closes: no PeerUp after the new ACK")
		frames(t, s, after)
		sc.delivered(t, 2)
		time.Sleep(time.Second)
		got := sc.msgs()
		if len(got) != 2 || !bytes.Equal(got[0].Payload, before) || !bytes.Equal(got[1].Payload, after) {
			t.Errorf("delivered %d frames, want [before after]: what is read while down is dropped, what follows its PeerUp delivered", len(got))
		}
	})
}

// TestNI2brOwnRestartFins: an own restart closes the replaced stream with a FIN, so the peer reads every frame the
// stream held, then its end, and does not restart (nothing was lost).
func TestNI2brOwnRestartFins(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(2141)
		nn.setJitter(1)
		a, b := nn.nodeAt(t, 1, true, p2p.Options{}), nn.nodeAt(t, 2, true, p2p.Options{})
		if err := a.Connect(t.Context(), b.Local(), b.Addrs()); err != nil {
			t.Fatal(err)
		}
		expectUp(t, a, b)
		ra, rb := record(t, a), record(t, b)
		if !b.StallLane("sync") { // the frames stay unread behind the restart
			t.Fatal("the sync lane's budget is not free")
		}
		want := numbered(5, 64)
		for _, p := range want {
			if err := a.Send(t.Context(), b.Local(), p); err != nil {
				t.Fatal(err)
			}
		}
		if !a.Resync(b.Local()) {
			t.Fatal("Resync = false, want a restart")
		}
		within(t, 10*time.Second, func() bool {
			return len(ra.of(transport.PeerDown, b.Local())) == 1 && len(ra.of(transport.PeerUp, b.Local())) == 1
		}, "a did not restart its own session")
		b.ResumeLane("sync")
		within(t, 10*time.Second, func() bool { return len(rb.of(transport.Message, a.Local())) == len(want) },
			"the replaced stream's frames were lost: it was reset instead of closed with a FIN")
		inOrder(t, rb.of(transport.Message, a.Local()), want, "the replaced stream")
		time.Sleep(70 * time.Second) // beyond the pace of any restart b could be owed
		if evs := rb.others(); len(evs) > 0 {
			t.Errorf("%s: b saw %v after a's own restart, want no event: a FIN at a frame boundary is no loss", ni2brEcho, evs)
		}
	})
}

// TestNI2brDiscardedSuccessorEndsClean: an acknowledged successor the sender discards before it installs it (the
// session moved on while it opened, swapOut) never carried a frame, so it ends with a FIN, not a reset: the receiver
// reads a stream that ended at a frame boundary and restarts nothing. A reset would be read as a possible loss (P-18).
func TestNI2brDiscardedSuccessorEndsClean(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(2161)
		a, b := nn.nodeAt(t, 1, true, p2p.Options{}), nn.nodeAt(t, 2, true, p2p.Options{})
		if err := a.Connect(t.Context(), b.Local(), b.Addrs()); err != nil {
			t.Fatal(err)
		}
		expectUp(t, a, b)
		rb := record(t, b)
		s, err := openAckedOn(t, a.Host(), libp2pID(t, b), p2p.ProtocolSync)
		if err != nil {
			t.Fatal(err)
		}
		if a.DiscardSuccessor(b.Local(), s) {
			t.Fatal("swapOut installed a successor of a stream that is not the current one")
		}
		time.Sleep(70 * time.Second) // beyond the pace of any restart b could be owed
		if evs := rb.others(); len(evs) > 0 {
			t.Errorf("%s: b saw %v after a discarded an acknowledged successor, want no event: it must end with a FIN", ni2brEcho, evs)
		}
	})
}

// TestNI2brReceiverRestartsPaced: the restarts a peer's abrupt ends cause follow rule OB-6: the first is at once, the
// next ones wait 2 s, 4 s, 8 s, doubling to a minute; a restart that waits is due, never dropped.
func TestNI2brReceiverRestartsPaced(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sc := newNI2brScene(t, 2151, false)
		gaps := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second, 32 * time.Second, time.Minute, time.Minute}
		for i := range len(gaps) + 1 {
			s := sc.open(t)
			frames(t, s, numbered(1, 64)...)
			sc.delivered(t, i+1)
			_ = s.Reset()
			// Each reset is followed by the PeerUp of the restart it causes, so that the next one finds a stream to replace.
			within(t, 2*time.Minute, func() bool { ups, _ := events(sc.ev, sc.peer()); return ups == i+1 }, ni2brSilent+": a reset was never answered by a restart")
		}
		downs := sc.ev.of(transport.PeerDown, sc.peer())
		if len(downs) != len(gaps)+1 {
			t.Fatalf("%d restarts, want %d (one per reset, none dropped)", len(downs), len(gaps)+1)
		}
		const slack = 200 * time.Millisecond
		for i, gap := range gaps {
			if got := downs[i+1].at.Sub(downs[i].at); got < gap-slack || got > gap+slack {
				t.Errorf("restart %d came %v after the one before, want %v (rule OB-6)", i+2, got, gap)
			}
		}
	})
}

// TestNI2brAckUnderBlockedHeads (§8.7.3, §16.1): the ACK of the stream a restart opens arrives while the peer floods
// its streams, on QUIC windows shrunk to the streams' own: the readers keep reading during the window, so the flood
// never holds the connection's credit from the ACK.
func TestNI2brAckUnderBlockedHeads(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const stream, conn = 128 << 10, 256 << 10
		sc := newNI2brScene(t, 2161, false, func(o *p2p.Options) { p2p.SetQUICWindows(o, stream, conn) })
		const ackLate = 2 * time.Second
		var slow atomic.Bool
		sc.raw.SetStreamHandler(p2p.ProtocolSync, func(s network.Stream) {
			if slow.Load() {
				time.Sleep(ackLate)
			}
			_, _ = s.Write([]byte{ackByte})
			_, _ = io.Copy(io.Discard, s)
			_ = s.Reset()
		})
		var heads []network.Stream
		for range 2 { // the head, and the stream that waits behind it: together they can take the connection's window
			heads = append(heads, sc.open(t))
		}
		frames(t, heads[0], numbered(1, 64)...)
		sc.delivered(t, 1)
		slow.Store(true)
		if !sc.b.Resync(sc.peer()) {
			t.Fatal("Resync = false, want a restart")
		}
		for _, s := range heads { // the peer floods while b waits for the ACK of its new stream
			go func() {
				for _, p := range numbered(512, 16<<10) {
					if frame.Write(s, p) != nil {
						return
					}
				}
			}()
		}
		within(t, 2*ackLate+10*time.Second, func() bool { ups, _ := events(sc.ev, sc.peer()); return ups == 1 },
			"the ACK of the restart's stream never passed the peer's flood: the readers stopped during the window")
	})
}

// TestNI2brFinInsideFrameIsLoss: a FIN inside a frame is no clean end. Our own writer never produces one (a restart that
// closes a stream while a Send is still writing it makes that write fail, and the failed write resets the stream: the
// next test), so it comes from a peer that cut its bytes: the receiver restarts its own session, the safe side of P-18.
func TestNI2brFinInsideFrameIsLoss(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		sc := newNI2brScene(t, 2171, false)
		s := sc.open(t)
		if _, err := s.Write([]byte{0, 0, 0, 1, 'a', 0, 0, 0, 5, 'b'}); err != nil { // a whole frame, then half of one
			t.Fatal(err)
		}
		sc.delivered(t, 1)
		_ = s.CloseWrite()
		sc.restarted(t, 1, 10*time.Second, "a FIN inside a frame")
	})
}

// TestNI2brRestartCutsFrameByReset: a restart (Node.Resync) that closes the stream while a Send of a large frame is
// still writing it: the write fails, so the frame is lost and the stream is reset, never ended with a FIN inside the
// frame. The writer restarts itself, and the receiver reads a reset after the ACK: a loss, so it restarts too.
func TestNI2brRestartCutsFrameByReset(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		nn := newNatNet(2172)
		nn.setJitter(1)
		ob := p2p.Options{}
		p2p.SetQUICWindows(&ob, 64<<10, 128<<10) // a frame of 4 MiB needs many round trips
		a, b := nn.nodeAt(t, 1, true, p2p.Options{}), nn.nodeAt(t, 2, true, ob)
		if err := a.Connect(t.Context(), b.Local(), b.Addrs()); err != nil {
			t.Fatal(err)
		}
		expectUp(t, a, b)
		ra, rb := record(t, a), record(t, b)
		sent := make(chan error, 1)
		go func() { sent <- a.Send(t.Context(), b.Local(), make([]byte, 4<<20)) }()
		time.Sleep(100 * time.Millisecond) // the frame is half way
		if !a.Resync(b.Local()) {
			t.Fatal("Resync = false, want a restart")
		}
		within(t, 10*time.Second, func() bool {
			return len(ra.of(transport.PeerDown, b.Local())) == 1 && len(ra.of(transport.PeerUp, b.Local())) == 1
		}, "the writer did not restart itself")
		if err := <-sent; err == nil {
			t.Error("Send of the cut frame returned nil: the writer does not know the frame is lost")
		}
		within(t, 10*time.Second, func() bool {
			return len(rb.of(transport.PeerDown, a.Local())) == 1 && len(rb.of(transport.PeerUp, a.Local())) == 1
		}, ni2brSilent+": b read the cut frame's end and did not restart")
		if got := rb.of(transport.Message, a.Local()); len(got) != 0 {
			t.Errorf("b delivered %d frames of the cut stream, want none", len(got))
		}
	})
}

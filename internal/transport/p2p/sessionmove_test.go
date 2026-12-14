package p2p_test

import (
	"context"
	"encoding/binary"
	"sync"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
)

// moveLog records the start of each move of the session onto a direct connection (the failUpgrade hook runs once per
// direct move, before its stream opens) and decides whether that move fails.
type moveLog struct {
	mu    sync.Mutex
	at    []time.Time
	fails func(n int, now time.Time) bool // n counts from 1
}

func (l *moveLog) hook(o *p2p.Options) {
	p2p.SetFailUpgrade(o, func() bool {
		l.mu.Lock()
		defer l.mu.Unlock()
		now := time.Now()
		l.at = append(l.at, now)
		return l.fails(len(l.at), now)
	})
}

// since returns the moves started at or after t.
func (l *moveLog) since(t time.Time) []time.Time {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []time.Time
	for _, a := range l.at {
		if !a.Before(t) {
			out = append(out, a)
		}
	}
	return out
}

// kinds returns the events that are not messages.
func (l *eventLog) kinds() []transport.Event {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out []transport.Event
	for _, ev := range l.evs {
		if ev.Kind != transport.Message {
			out = append(out, transport.Event{Kind: ev.Kind, Peer: ev.Peer})
		}
	}
	return out
}

// messages returns the payloads received.
func (l *eventLog) messages() [][]byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	var out [][]byte
	for _, ev := range l.evs {
		if ev.Kind == transport.Message {
			out = append(out, ev.Payload)
		}
	}
	return out
}

// relayedWithDirect starts a and b behind NATs, up through the relay, then lifts the block until each holds a direct
// connection to the other, and returns when that is so. la and lb (may be nil) hook each node's direct moves.
func relayedWithDirect(t *testing.T, nn *natNet, la, lb *moveLog) (a, b *simNode, direct time.Time) {
	t.Helper()
	relays := nn.relay(t, p2p.RelayOptions{})
	oa, ob := p2p.Options{Relays: relays}, p2p.Options{Relays: relays}
	if la != nil {
		la.hook(&oa)
	}
	if lb != nil {
		lb.hook(&ob)
	}
	nn.blockDirect(true)
	a = nn.node(t, 1, oa)
	b = nn.node(t, 2, ob)
	wantEachOther(a, b)
	expectUp(t, a, b)
	nn.blockDirect(false)
	waitBothDirect(t, a, b)
	return a, b, time.Now()
}

// waitBothDirect returns once a and b each hold a direct connection to the other.
func waitBothDirect(t *testing.T, a, b *simNode) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Minute)
	for !a.HasDirect(b.Local()) || !b.HasDirect(a.Local()) {
		if time.Now().After(deadline) {
			t.Fatalf("no direct connection: %s", a.UpgradeDebug(b.Local()))
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func sessionDirect(n, to *simNode) bool {
	d, ok := n.OutDirect(to.Local())
	return ok && d
}

// H-21 (NI5): the first three moves onto the direct connection are abandoned; the node tries again after 1, 2 and
// 4 s (± 25 %), so both sessions run on the direct connection within 1.25 · 7 s plus an opening's budget of the
// direct connection, with no event on either side and every frame delivered in order.
func TestMoveRetriesUntilDirect(t *testing.T) {
	forSeeds(t, func(t *testing.T, nn *natNet) {
		first3 := func(n int, _ time.Time) bool { return n <= 3 }
		la, lb := &moveLog{fails: first3}, &moveLog{fails: first3}
		a, b, direct := relayedWithDirect(t, nn, la, lb)
		ea, eb := watchEvents(t, a), watchEvents(t, b)
		var buf [8]byte
		sent := uint64(0)
		bound := direct.Add(time.Duration(1.25*7*float64(time.Second)) + 15*time.Second)
		for !sessionDirect(a, b) || !sessionDirect(b, a) {
			if time.Now().After(bound) {
				t.Fatalf("H-21: sessions direct a=%v b=%v %v after the direct connection; moves a=%d b=%d",
					sessionDirect(a, b), sessionDirect(b, a), time.Since(direct), len(la.since(direct)), len(lb.since(direct)))
			}
			sent++
			binary.BigEndian.PutUint64(buf[:], sent)
			if err := a.Send(t.Context(), b.Local(), buf[:]); err != nil {
				t.Fatalf("Send frame %d: %v", sent, err)
			}
			time.Sleep(100 * time.Millisecond)
		}
		if moves := len(la.since(time.Time{})); moves < 4 {
			t.Fatalf("H-21: %d direct moves on a, want at least 4 (three abandoned, then the one kept)", moves)
		}
		time.Sleep(2 * time.Second) // the frames in flight land
		if k := ea.kinds(); len(k) > 0 {
			t.Errorf("H-21: a saw %v during the moves, want no event", k)
		}
		if k := eb.kinds(); len(k) > 0 {
			t.Errorf("H-21: b saw %v during the moves, want no event", k)
		}
		got := eb.messages()
		if uint64(len(got)) != sent {
			t.Fatalf("H-21: b got %d frames, a sent %d", len(got), sent)
		}
		for i, p := range got {
			if v := binary.BigEndian.Uint64(p); v != uint64(i+1) {
				t.Fatalf("H-21: frame %d is %d, want in order", i+1, v)
			}
		}
	})
}

// H-21 (NI5): with every move abandoned, the node keeps trying and paces its attempts by the backoff. Over 5 minutes
// from the direct connection, the lower edge of the schedule (0.75 · 1 s · 2^(k-1), capped at 22.5 s) allows 18
// attempts, plus one immediate move after the DCUtR call that made the connection (H-13): at most 19. Its upper edge
// (1.25 · …, capped at 37.5 s) forces at least 12, and no gap between two attempts, or after the last one, may exceed
// that cap: the 30 s cap holds.
func TestMovePaced(t *testing.T) {
	forSeeds(t, func(t *testing.T, nn *natNet) {
		always := func(int, time.Time) bool { return true }
		la := &moveLog{fails: always}
		a, b, direct := relayedWithDirect(t, nn, la, nil)
		time.Sleep(5 * time.Minute)
		if !a.HasDirect(b.Local()) {
			t.Fatalf("H-21: the direct connection closed during the test")
		}
		at := la.since(direct.Add(-time.Second))
		if n := len(at); n > 19 || n < 12 {
			t.Fatalf("H-21: %d moves in 5 minutes with every move abandoned, want 12 to 19", n)
		}
		const capWait = 37500 * time.Millisecond // 30 s · 1.25
		for i, prev := range at {
			next := direct.Add(5 * time.Minute)
			if i+1 < len(at) {
				next = at[i+1]
			}
			if gap := next.Sub(prev); gap > capWait {
				t.Fatalf("H-21: %v after move %d with no attempt, want at most %v (cap 30 s, + 25 %%)", gap, i+1, capWait)
			}
		}
	})
}

// H-21 (NI5), the defect of run 49176054304: two circuits held (every move onto the circuit H-15 keeps fails, so
// nobody calls DCUtR and resolveDuplicate leaves the move to the direct connection to maybeUpgrade), then a direct
// connection whose first move fails on each side. Before H-21 nothing tried again: both sessions stayed on their
// circuits until the relay died (2026-12-14, seeds 3 and 7). With H-21 they leave the circuits; the relay then goes
// dark at 60 s with no PeerDown on either side, and frames still flow both ways.
func TestMoveRelayDiesAfterRetries(t *testing.T) {
	forSeeds(t, func(t *testing.T, nn *natNet) {
		relays := nn.relay(t, p2p.RelayOptions{})
		oa, ob := p2p.Options{Relays: relays}, p2p.Options{Relays: relays}
		first := func(n int, _ time.Time) bool { return n == 1 }
		la, lb := &moveLog{fails: first}, &moveLog{fails: first}
		la.hook(&oa)
		lb.hook(&ob)
		never := func() bool { return true }
		p2p.SetFailCircuitMove(&oa, never)
		p2p.SetFailCircuitMove(&ob, never)
		nn.blockDirect(true)
		a := nn.node(t, 1, oa)
		b := nn.node(t, 2, ob)
		wantEachOther(a, b)
		expectUp(t, a, b)
		time.Sleep(5 * time.Second)
		nn.blockDirect(false)
		waitBothDirect(t, a, b)
		direct := time.Now()
		ea, eb := watchEvents(t, a), watchEvents(t, b)
		time.Sleep(time.Until(direct.Add(60 * time.Second)))
		nn.setBlackout(nn.byExt[relayIP+":8000"], true)
		for i := range 60 {
			ctx, cancel := context.WithTimeout(t.Context(), time.Second)
			_ = a.Send(ctx, b.Local(), []byte{1, byte(i)})
			_ = b.Send(ctx, a.Local(), []byte{2, byte(i)})
			cancel()
			time.Sleep(time.Second)
		}
		for name, e := range map[string]*eventLog{"a": ea, "b": eb} {
			if k := e.kinds(); len(k) > 0 {
				t.Errorf("H-21: %s saw %v, want no event: the sessions should have left the circuits before the relay died", name, k)
			}
		}
		if len(ea.messages()) < 55 || len(eb.messages()) < 55 {
			t.Errorf("H-21: frames after the relay died: a got %d, b got %d of 60", len(ea.messages()), len(eb.messages()))
		}
	})
}

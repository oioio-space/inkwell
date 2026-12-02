package p2p_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
)

// Block P2PT1 (plan docs/plans/2026-12-02-p2pt1-upgrade-late-arm.md): the « kept two circuits » arm of
// TestUpgradeLateLinkClosed plays a scene instead of betting on a race. With two circuits at b, b's first call
// is cancelled (H-6), nobody calls while two are held (H-15) and b's next call waits H-4's spacing; a's own
// preliminary dial could land first, and H-19 keeps that link too (a wants b). The scene removes every way but
// b's late dial for a to open the direct link, and checkScene proves it did.

// errStubbed is what the stubs of the scene return: a call that opens nothing.
var errStubbed = errors.New("stubbed call")

// openPinhole lets the packets of to into from's NAT, as if from had sent to to.
func (nn *natNet) openPinhole(from, to *simNode) {
	nn.mu.Lock()
	defer nn.mu.Unlock()
	from.end.sent[to.end.extAddr()] = struct{}{}
}

// timedCall is a call the upgrader of a node started, with when.
type timedCall struct {
	action string
	at     time.Time
}

// String is the call with when, for the check's messages.
func (c timedCall) String() string { return c.action + "@" + c.at.Format("05.000") }

// circuitScene is the scene of the arm: a and b both want each other and dial each other's circuit at once.
type circuitScene struct {
	nn     *natNet
	a, b   *simNode
	ac, bc *connLog

	answered atomic.Bool  // a answered a DCUtR round
	aCalls   atomic.Int64 // calls of a's upgrader
	aHits    atomic.Int64 // calls that reached a's stubs

	mu      sync.Mutex
	bCalls  []timedCall
	start   time.Time
	wantNil time.Time // b stopped wanting a
}

// newCircuitScene returns the scene on seed. control is the negative control: a's one-shot is on, b's dial
// blocks, and both NATs let the other in, so that a's plain dial is the one that lands.
func newCircuitScene(t *testing.T, seed uint64, control bool) *circuitScene {
	t.Helper()
	sc := &circuitScene{nn: newNatNet(seed)}
	sc.nn.setDirectDelay(lateDelay)
	sc.nn.blockDirect(true)
	relays := sc.nn.relay(t, p2p.RelayOptions{})
	var oa, ob p2p.Options
	oa.Relays, ob.Relays = relays, relays
	p2p.SetOnAnswerDial(&oa, func(transport.PeerID) { sc.answered.Store(true) })
	p2p.SetOnUpgradeCall(&oa, func(transport.PeerID, string) { sc.aCalls.Add(1) })
	hit := func(context.Context, transport.PeerID) error { sc.aHits.Add(1); return errStubbed }
	p2p.SetPuncher(&oa, hit)
	p2p.SetDirectDial(&oa, hit)
	if !control {
		p2p.SetNoAutoPunch(&oa)
	}
	p2p.SetNoAutoPunch(&ob)
	p2p.SetPuncher(&ob, func(context.Context, transport.PeerID) error { return errStubbed })
	if control {
		p2p.SetDirectDial(&ob, func(ctx context.Context, _ transport.PeerID) error {
			<-ctx.Done()
			return ctx.Err()
		})
	}
	p2p.SetOnUpgradeCall(&ob, func(_ transport.PeerID, action string) {
		sc.mu.Lock()
		defer sc.mu.Unlock()
		sc.bCalls = append(sc.bCalls, timedCall{action: action, at: time.Now()})
	})
	sc.a = sc.nn.node(t, 1, oa)
	sc.b = sc.nn.node(t, 2, ob)
	return sc
}

// play runs the scene: both dial, b holds two circuits, stops wanting a, one circuit closes, the direct path
// opens, and the link that lands is given 5 s to be closed.
func (sc *circuitScene) play(t *testing.T, control bool) {
	t.Helper()
	waitRelayAddr(t, sc.a)
	waitRelayAddr(t, sc.b)
	sc.ac, sc.bc = watchConns(t, sc.a, sc.b), watchConns(t, sc.b, sc.a)
	sc.nn.openPinhole(sc.a, sc.b) // b's dial enters a's NAT
	if control {
		sc.nn.openPinhole(sc.b, sc.a) // and a's enters b's
	}
	sc.start = time.Now()
	sc.a.Want(map[transport.PeerID][]string{sc.b.Local(): relayAddrs(sc.b)})
	sc.b.Want(map[transport.PeerID][]string{sc.a.Local(): relayAddrs(sc.a)})
	deadline := time.Now().Add(wait)
	for in, out := sc.b.Circuits(sc.a.Local()); in+out < 2; in, out = sc.b.Circuits(sc.a.Local()) {
		if time.Now().After(deadline) || len(sc.bc.direct(sc.start, false)) > 0 {
			t.Fatalf("scene: b never held two circuits to a: %v", conns(sc.b, sc.a.Local()))
		}
		time.Sleep(time.Millisecond)
	}
	sc.b.Want(nil)
	sc.wantNil = time.Now()
	waitCircuits(t, sc.b, sc.a.Local(), 0, 1) // the inbound one closes: b keeps the circuit it dialled
	sc.nn.blockDirect(false)
	deadline = time.Now().Add(time.Minute)
	for !sc.b.HasDirect(sc.a.Local()) {
		if time.Now().After(deadline) {
			t.Fatalf("scene: no direct connection at b after a minute; %s", sc.b.UpgradeDebug(sc.a.Local()))
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(5 * time.Second)
}

// checkScene reports to tb what the played scene did not do: « scene: » for a staging that failed (a link the
// scene must make impossible), « H-19 kept link closed » for the rule itself.
func (sc *circuitScene) checkScene(tb testing.TB) {
	tb.Helper()
	const what = "two circuits"
	if sc.answered.Load() {
		tb.Errorf("scene: a answered a DCUtR round")
	}
	if rs := sc.ac.direct(sc.start, true); len(rs) > 0 {
		tb.Errorf("scene: a registered %d outbound direct connections (its landing opens the link): %s", len(rs), rs[0].c.RemoteMultiaddr())
	}
	if calls, hits := sc.aCalls.Load(), sc.aHits.Load(); calls < 1 || hits != calls {
		tb.Errorf("scene: a made %d upgrade calls, %d reached its stubs (want at least one, all)", calls, hits)
	}
	rs := sc.bc.direct(sc.start, false)
	if len(rs) != 1 {
		tb.Errorf("scene: b registered %d direct connections, want exactly one", len(rs))
		return
	}
	r := rs[0]
	if dir := r.c.Stat().Direction; dir != network.DirOutbound {
		tb.Errorf("scene: b's direct connection is %s from %s, want Outbound (b's own dial; Inbound is a's landing)", dir, r.c.RemoteMultiaddr())
		return
	}
	if r.c.IsClosed() {
		tb.Errorf("H-19 kept link closed (%s): %s registered at %v, closed %v later", what, r.c.RemoteMultiaddr(), r.at.Format("15:04:05.000"), r.closedAt.Sub(r.at))
	}
	if direct, ok := sc.b.OutDirect(sc.a.Local()); !ok || !direct {
		tb.Errorf("H-19 kept link closed (%s): the session is not on a direct connection (ok %v, direct %v)", what, ok, direct)
	}
	// b's dial that landed started after the duplicate's close and after b stopped wanting a, and landed
	// while b held the surviving circuit: H-19's own case (a circuit held, a not wanted).
	circuits := sc.bc.circuits(sc.start)
	var closedAt time.Time // when the duplicate circuit closed
	closed := 0
	for _, c := range circuits {
		if !c.closedAt.IsZero() {
			closed, closedAt = closed+1, c.closedAt
		}
	}
	if len(circuits) != 2 || closed != 1 {
		tb.Errorf("scene: b registered %d circuits and %d closed, want two and one: %s", len(circuits), closed, sc.circuitLife())
	}
	sc.mu.Lock()
	calls := append([]timedCall(nil), sc.bCalls...)
	sc.mu.Unlock()
	// The landing is the last call b started before it (the upgrader has one call at a time, H-14): a dial
	// started after the close and after b.Want(nil), not an earlier dial that happened to start in time.
	var last timedCall
	for _, c := range calls {
		if !c.at.After(r.at) {
			last = c
		}
	}
	if last.action != "dial" || last.at.Before(closedAt) || last.at.Before(sc.wantNil) {
		tb.Errorf("scene: no dial of b started after the duplicate's close and b.Want(nil) and before the landing at %v: %v (scene started %v); wantNil %v; circuits %s", r.at.Sub(sc.start), calls, sc.start.Format("05.000"), sc.wantNil.Sub(sc.start), sc.circuitLife())
	}
	survivor := false
	for _, c := range circuits {
		survivor = survivor || c.closedAt.IsZero() || c.closedAt.After(r.at)
	}
	if !survivor {
		tb.Errorf("scene: b held no circuit when its direct connection landed at %v", r.at.Sub(sc.start))
	}
}

// circuits returns the circuits registered after since.
func (l *connLog) circuits(since time.Time) []*connRec {
	l.mu.Lock()
	defer l.mu.Unlock()
	var rs []*connRec
	for _, r := range l.conns {
		if isCircuitAddr(r.c.RemoteMultiaddr()) && !r.at.Before(since) {
			rs = append(rs, &connRec{c: r.c, at: r.at, closedAt: r.closedAt})
		}
	}
	return rs
}

// tbRecorder is a testing.TB that records what is reported to it, for the negative control.
type tbRecorder struct {
	testing.TB
	mu   sync.Mutex
	msgs []string
}

func (r *tbRecorder) Helper() {}

func (r *tbRecorder) Errorf(format string, args ...any) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.msgs = append(r.msgs, fmt.Sprintf(format, args...))
}

// runTwoCircuits plays the scene on seed and checks it.
func runTwoCircuits(t *testing.T, seed uint64) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		sc := newCircuitScene(t, seed, false)
		sc.play(t, false)
		sc.checkScene(t)
	})
}

// TestUpgradeLateTwoCircuitsSeeds plays the scene of the arm on 120 network seeds (block P2PT1): a landing that
// is not b's late dial is a failure of the scene, and the run shows it.
func TestUpgradeLateTwoCircuitsSeeds(t *testing.T) {
	for seed := uint64(1); seed <= 120; seed++ {
		t.Run(fmt.Sprintf("seed%d", seed), func(t *testing.T) { runTwoCircuits(t, seed) })
	}
}

// circuitLife describes the circuits b registered, for the check's messages.
func (sc *circuitScene) circuitLife() string {
	var out []string
	for _, c := range sc.bc.circuits(sc.start) {
		end := "open"
		if !c.closedAt.IsZero() {
			end = c.closedAt.Sub(sc.start).String()
		}
		out = append(out, fmt.Sprintf("%s +%v..%s", c.c.Stat().Direction, c.at.Sub(sc.start), end))
	}
	return fmt.Sprint(out)
}
